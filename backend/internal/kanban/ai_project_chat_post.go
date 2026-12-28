package kanban

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// POST /api/projects/{id}/ai-chat, one step per function: read the request, find the
// conversation (ai_project_chat_conversation.go), admit it (limits), load what the model is
// given, ask the model, then store and answer.

const (
	// maxProjectChatModelCalls is the most model calls for one user message (fewer when little
	// of the credit limit is left: projectChatModelCallBudget).
	maxProjectChatModelCalls = 4
	// maxProjectChatDuration limits the model calls and tool runs of one user message together.
	// Plus projectChatAfterModelReserve it must stay below ProjectChatRequestTimeout.
	maxProjectChatDuration = 40 * time.Second
	// ProjectChatRequestTimeout is the request limit of POST /api/projects/{id}/ai-chat only
	// (every other route keeps RequestTimeout). nginx waits 60 seconds.
	ProjectChatRequestTimeout = 50 * time.Second
	// projectChatUsageRecordTimeout is how long recording the usage may take once the client is gone.
	projectChatUsageRecordTimeout = 3 * time.Second
	// projectChatStoreTimeout is how long storing the answer may take (also once the client is gone).
	projectChatStoreTimeout = createReserve
	// projectChatAfterModelReserve is the time kept for what follows the model: recording the
	// usage and storing the answer, each with its own limit, one after the other. If only the
	// storing were kept, both being slow would let the request time out (503) after the answer
	// was stored, and the retry would ask the question twice.
	projectChatAfterModelReserve = projectChatUsageRecordTimeout + projectChatStoreTimeout
	// Placeholder ids of the two messages of unstoredProjectChatTurn: negative, so they cannot
	// collide with a stored id or with each other (the screen keys its list by id).
	unstoredProjectChatUserID      int64 = -2
	unstoredProjectChatAssistantID int64 = -1
)

func (h handler) postProjectAIChat(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeProjectChatRequest(w, r)
	if !ok {
		return
	}
	user, project, ok := h.projectChatScope(w, r)
	if !ok {
		return
	}
	if err := h.repo.AssertProjectAIChatImagesPending(r.Context(), project.ID, user.ID, req.ImageIds); err != nil {
		invalid(w, msgProjectChatImageIDsInvalid)
		return
	}
	// Decided before the model is called: the history is read from this conversation and the
	// answer is stored in it. A conversation that is not the caller's is 404 here, before 503.
	conversation, ok := h.resolveProjectChatConversation(w, r, project.ID, user.ID, req)
	if !ok {
		return
	}
	// replaceFromMessageId is checked before admit (400 before 503/429) and before any DELETE.
	// One List: validated truncated history is passed to load so admit 後に再 List しない.
	replaceHistory, replaceListed, ok := h.prepareProjectChatReplace(w, r, project.ID, user.ID, conversation, req)
	if !ok {
		return
	}
	admission, ok := h.admitProjectChat(w, r, user.ID, req.provider(), req.Model)
	if !ok {
		return
	}
	defer admission.release()

	in, err := h.loadProjectChatInput(r.Context(), project, &user, conversation, req, replaceHistory, replaceListed)
	if err != nil {
		fail(w, err)
		return
	}
	chatCtx, cancel, hasTime := projectChatContext(r.Context())
	defer cancel()
	if !hasTime {
		slog.Error("project ai chat skipped", "kind", "no_time")
		aiChatFailed(w)
		return
	}
	admission.use.count() // model call starts; counts even if the chat fails
	stream := (*projectChatSSE)(nil)
	if ProjectChatWantsStream(r) {
		stream = newProjectChatSSE(w)
	}
	maxModelCalls := projectChatModelCallBudget(admission.usage, projectChatCallEstimate(in.system, in.turns, h.chatMaxOutputTokens))
	answer, ok := h.askProjectChat(chatCtx, w, stream, r, project.ID, &user, admission.model, in, maxModelCalls)
	if !ok {
		return
	}
	turn := ProjectAITurn{Title: projectAIConversationTitle(req.Message), UserBody: req.Message,
		AssistantBody: answer.text, InputTokens: answer.inTok, OutputTokens: answer.outTok, Proposals: answer.proposals,
		ImageIDs: req.ImageIds}
	stored, err := h.storeProjectChatTurn(r.Context(), project.ID, user.ID, conversation, turn, req.ReplaceFromMessageID)
	if err != nil {
		if errors.Is(err, ErrProjectAIReplaceStale) {
			if stream != nil && stream.started {
				// Deltas are already on the wire: a JSON body would corrupt the event stream.
				_ = stream.writeEvent("error", map[string]string{"code": "invalid", "message": msgProjectChatReplaceInvalid})
				return
			}
			invalid(w, msgProjectChatReplaceInvalid)
			return
		}
		stage := "append"
		if req.ReplaceFromMessageID != nil {
			stage = "replace"
		}
		if stream != nil {
			_ = stream.writeEvent("error", map[string]string{"code": "server_error", "message": "処理に失敗しました。時間をおいて再試行してください。"})
			logProjectChatStorageFailed(stage, err)
			return
		}
		projectChatStorageFailed(w, stage, err)
		return
	}
	before := projectChatHistoryInStored(stored.ID, projectChatConversationID(conversation), in.history)
	if stream != nil {
		h.replyProjectChatTurnSSE(stream, r, project.ID, user.ID, stored, before, turn)
		return
	}
	h.replyProjectChatTurn(w, r, project.ID, user.ID, stored, before, turn)
}

// ---- 1. the request ----

type projectAIChatRequest struct {
	Message         string `json:"message"`
	FocusItemNumber *int64 `json:"focusItemNumber"`
	// ConversationID continues that conversation, NewConversation starts one; with neither
	// the message continues the latest conversation. Both together are refused.
	ConversationID  *int64 `json:"conversationId"`
	NewConversation bool   `json:"newConversation"`
	// ReplaceFromMessageID, when set, replaces that user message and everything after it.
	// Requires ConversationID; refused with NewConversation.
	ReplaceFromMessageID *int64 `json:"replaceFromMessageId"`
	// CrossProjectSearch, when true, widens read tools across projects the user may view.
	// Nil or false keeps the URL project only. The server (not the UI) decides the scope.
	CrossProjectSearch *bool `json:"crossProjectSearch"`
	// ImageIds are pending uploads from POST .../ai-chat-images (0–4). Refused with replace.
	ImageIds []int64 `json:"imageIds"`
	// Provider chooses the model: AIProviderClaude or AIProviderOpenAI. Nil takes the first one
	// that is configured.
	Provider *string `json:"provider"`
	Model    *string `json:"model"`
}

// provider is the chosen provider, or "" for the default.
func (req projectAIChatRequest) provider() string {
	if req.Provider == nil {
		return ""
	}
	return *req.Provider
}

func (req projectAIChatRequest) crossProjectSearchEnabled() bool {
	return req.CrossProjectSearch != nil && *req.CrossProjectSearch
}

const (
	msgProjectChatReplaceAndNew            = "replaceFromMessageId と newConversation は同時に指定できません。"
	msgProjectChatReplaceNeedsConversation = "replaceFromMessageId を指定するときは conversationId が必要です。"
	msgProjectChatReplaceInvalidID         = "replaceFromMessageId は正の整数を指定してください。"
	msgProjectChatReplaceInvalid           = "編集対象のメッセージが不正です。"
	msgChooseChatModel                     = "選んだモデルは使えません。使うAIを選び直してください。"
	msgProjectChatProviderInvalid          = "provider は claude か openai を指定してください。"
)

// decodeProjectChatRequest reads and checks the body. It answers 415 or 400 itself.
// The returned Message is the normalized one.
func (h handler) decodeProjectChatRequest(w http.ResponseWriter, r *http.Request) (projectAIChatRequest, bool) {
	if !isJSONRequest(r) {
		aiChatUnsupportedMediaType(w)
		return projectAIChatRequest{}, false
	}
	var req projectAIChatRequest
	if !decode(w, r, &req) {
		return projectAIChatRequest{}, false
	}
	if req.Provider != nil && !slices.Contains(projectChatProviders, *req.Provider) {
		invalid(w, msgProjectChatProviderInvalid)
		return projectAIChatRequest{}, false
	}
	if req.Model != nil && (req.Provider == nil || *req.Model == "") {
		invalid(w, msgChooseChatModel)
		return projectAIChatRequest{}, false
	}
	ids, err := normalizeProjectChatImageIDs(req.ImageIds)
	if err != nil {
		invalid(w, msgProjectChatImageIDsInvalid)
		return projectAIChatRequest{}, false
	}
	req.ImageIds = ids
	if req.ReplaceFromMessageID != nil && len(req.ImageIds) > 0 {
		invalid(w, msgProjectChatImagesWithReplace)
		return projectAIChatRequest{}, false
	}
	if strings.TrimSpace(req.Message) == "" {
		if len(req.ImageIds) == 0 {
			aiChatInvalidMessage(w, h.messageMax)
			return projectAIChatRequest{}, false
		}
		req.Message = ""
	} else {
		msg, ok := NormalizeAIChatMessage(req.Message, h.messageMax)
		if !ok {
			aiChatInvalidMessage(w, h.messageMax)
			return projectAIChatRequest{}, false
		}
		req.Message = msg
	}
	if req.FocusItemNumber != nil && *req.FocusItemNumber <= 0 {
		invalid(w, "focusItemNumber は正のアイテム番号を指定してください。")
		return projectAIChatRequest{}, false
	}
	if req.ConversationID != nil && *req.ConversationID <= 0 {
		invalid(w, msgProjectAIConversationInvalidID)
		return projectAIChatRequest{}, false
	}
	if req.ConversationID != nil && req.NewConversation {
		invalid(w, msgProjectChatConversationAndNew)
		return projectAIChatRequest{}, false
	}
	if req.ReplaceFromMessageID != nil {
		if *req.ReplaceFromMessageID <= 0 {
			invalid(w, msgProjectChatReplaceInvalidID)
			return projectAIChatRequest{}, false
		}
		if req.NewConversation {
			invalid(w, msgProjectChatReplaceAndNew)
			return projectAIChatRequest{}, false
		}
		if req.ConversationID == nil {
			invalid(w, msgProjectChatReplaceNeedsConversation)
			return projectAIChatRequest{}, false
		}
	}
	return req, true
}

// prepareProjectChatReplace checks replaceFromMessageId (missing / not user / not last user → 400)
// before admit and any DELETE. When replacing, listed is true and history is the truncated slice
// for the model (may be empty). When not replacing, listed is false and load Lists as usual.
func (h handler) prepareProjectChatReplace(w http.ResponseWriter, r *http.Request, projectID, userID int64, conversation *ProjectAIConversation, req projectAIChatRequest) (history []ProjectAIMessage, listed, ok bool) {
	if req.ReplaceFromMessageID == nil {
		return nil, false, true
	}
	// Invariant: decode requires conversationId with replace; resolve returns that
	// conversation or 404 before we get here (conversation is never nil for replace).
	if conversation == nil {
		fail(w, errors.New("replaceFromMessageId without resolved conversation"))
		return nil, false, false
	}
	msgs, err := h.repo.ListProjectAIMessages(r.Context(), projectID, userID, conversation.ID)
	if err != nil {
		fail(w, err)
		return nil, false, false
	}
	if !projectChatReplaceTargetOK(msgs, *req.ReplaceFromMessageID) {
		invalid(w, msgProjectChatReplaceInvalid)
		return nil, false, false
	}
	return projectChatHistoryBeforeReplace(msgs, *req.ReplaceFromMessageID), true, true
}

// ---- 2. the conversation: ai_project_chat_conversation.go ----

// ---- 3. the limits ----

// projectChatAdmission is what an admitted project chat holds until it ends: the user's
// single running chat, the reserved AI use and one of the shared AI slots.
type projectChatAdmission struct {
	h           handler
	userID      int64
	use         *aiUse
	releaseSlot func()
	model       ProjectChatModel // the one that answers
	// usage is the AI usage read when the chat was admitted; it sets the model call budget.
	usage AIUsage
}

// admitProjectChat checks, in this order: chat and the chosen provider configured (503), credit
// limit, one running chat per user (429), rate limit, daily limit, a free slot (429). It answers a
// rejection itself and then holds nothing. The caller must release an admission it got.
func (h handler) admitProjectChat(w http.ResponseWriter, r *http.Request, userID int64, provider string, name *string) (*projectChatAdmission, bool) {
	hidden, err := h.repo.HiddenChatModels(r.Context(), userID)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	if provider != AIProviderOpenAI {
		h = h.withStoredClaude(r.Context())
	}
	visible := h.projectModels.visible(hidden)
	if provider == AIProviderOpenAI || (provider == "" && len(visible) == 0) {
		visible = h.withStoredOpenAI(r.Context()).projectModels.visible(hidden)
	}
	if len(visible) == 0 && name == nil {
		projectChatNotConfigured(w)
		return nil, false
	}
	model, ok := visible.choose(provider, name)
	if !ok {
		if name != nil {
			invalid(w, msgChooseChatModel)
		} else {
			projectChatProviderNotConfigured(w)
		}
		return nil, false
	}
	usage, ok := h.aiUsageUnlessCreditLimitReached(w, r, aiChatError)
	if !ok {
		return nil, false
	}
	// One project chat per user at a time. Checked before the rate limit so a rejected
	// second request does not use up a reservation.
	if !h.projectChats.begin(userID) {
		aiChatBusy(w)
		return nil, false
	}
	use, ok := h.reserveAIUse(w, r, AIDailyChat, aiChatError)
	if !ok {
		// Nothing was reserved: only the running chat is given back.
		h.projectChats.end(userID)
		return nil, false
	}
	a := &projectChatAdmission{h: h, userID: userID, use: use, model: model, usage: usage}
	releaseSlot, acquired := h.acquireSlot()
	if !acquired {
		defer a.release()
		aiChatBusy(w)
		return nil, false
	}
	a.releaseSlot = releaseSlot
	return a, true
}

// release gives back the slot, the AI use (unless it counts) and the user's running chat.
func (a *projectChatAdmission) release() {
	if a.releaseSlot != nil {
		a.releaseSlot()
	}
	a.use.release()
	a.h.projectChats.end(a.userID)
}

// ---- 4. what the model is given ----

// projectChatInput is everything read before the model is called.
type projectChatInput struct {
	system       string
	turns        []ChatTurn         // the history for the model, ending with the new message
	columns      projectColumns     // of the conversation's project: what a proposal may use
	searched     []Column           // of every project the search covers: the statuses to filter by and to show in results
	searchLabels []Label            // the labels search_items knows: of every usable project when crossProject is set
	history      []ProjectAIMessage // the conversation's stored messages as they were before this message
	crossProject bool
	projectNames map[int64]string
}

// loadProjectChatInput reads the columns, the open item and the history (in this order). The
// history is the one of the conversation the message continues; a new conversation has none.
// When replaceListed is true, replaceHistory (possibly empty) is used as-is; otherwise List.
func (h handler) loadProjectChatInput(ctx context.Context, project Project, user *User, conversation *ProjectAIConversation, req projectAIChatRequest, replaceHistory []ProjectAIMessage, replaceListed bool) (projectChatInput, error) {
	usable, err := h.repo.Columns(ctx)
	if err != nil {
		return projectChatInput{}, err
	}
	columns := columnsOf(usable, project.ID)
	searched := []Column(columns)
	cross := req.crossProjectSearchEnabled()
	if cross {
		searched = usable
	}
	labels, err := h.repo.ListLabels(ctx, project.ID)
	if err != nil {
		return projectChatInput{}, err
	}
	focus, err := h.loadProjectChatFocus(ctx, project.ID, req.FocusItemNumber, user)
	if err != nil {
		return projectChatInput{}, err
	}
	history := []ProjectAIMessage{}
	if replaceListed {
		history = replaceHistory
		if history == nil {
			history = []ProjectAIMessage{}
		}
	} else if conversation != nil {
		if history, err = h.repo.ListProjectAIMessages(ctx, project.ID, user.ID, conversation.ID); err != nil {
			return projectChatInput{}, err
		}
	}
	names, err := h.projectChatNameMap(ctx, project, cross)
	if err != nil {
		return projectChatInput{}, err
	}
	pastImages, err := h.repo.ListProjectAIChatImagesByMessageIDs(
		ctx, project.ID, user.ID,
		userMessageIDsForPastModelImages(history, h.historyTurns, projectChatImageHistoryTurns),
	)
	if err != nil {
		return projectChatInput{}, err
	}
	currentImages, err := h.loadPendingChatImages(ctx, project.ID, user.ID, req.ImageIds)
	if err != nil {
		return projectChatInput{}, err
	}
	in := newProjectChatInput(project.Name, h.now(), columns, searched, labels, focus, history, req.Message, currentImages, pastImages, h.historyTurns, cross, names)
	if cross {
		// The prompt lists the labels of this project only; the search takes those of every project it covers.
		if in.searchLabels, err = h.repo.ListUsableLabels(ctx); err != nil {
			return projectChatInput{}, err
		}
	}
	return in, nil
}

// projectChatNameMap returns project id→name for tool results. Cross-project loads all
// projects; otherwise only the URL project is needed.
func (h handler) projectChatNameMap(ctx context.Context, project Project, cross bool) (map[int64]string, error) {
	if !cross {
		return map[int64]string{project.ID: project.Name}, nil
	}
	projects, err := h.repo.ListProjects(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(projects))
	for _, p := range projects {
		names[p.ID] = p.Name
	}
	return names, nil
}

// newProjectChatInput builds the prompt and the turns from what was read. No I/O: now is
// only used for today's date in the prompt.
func newProjectChatInput(projectName string, now time.Time, columns projectColumns, searched []Column, labels []Label, focus *projectChatFocus, history []ProjectAIMessage, message string, currentImages []ChatImage, pastImages map[int64][]ChatImage, historyTurns int, crossProject bool, projectNames map[int64]string) projectChatInput {
	turns := selectProjectChatHistoryForModel(history, historyTurns, pastImages)
	turns = append(turns, ChatTurn{Role: AIRoleUser, Body: message, Images: currentImages})
	if projectNames == nil {
		projectNames = map[int64]string{}
	}
	return projectChatInput{
		system:       buildProjectChatSystem(projectName, now, columns, searched, labels, focus, crossProject),
		turns:        turns,
		columns:      columns,
		searched:     searched,
		searchLabels: labels,
		history:      history,
		crossProject: crossProject,
		projectNames: projectNames,
	}
}

// loadProjectChatFocus loads the open item for the prompt. A missing, trashed or hidden item
// is not an error: it gives nil, so the chat goes on without it and does not reveal whether
// the item exists. Any other failure is returned (never turned into "no item").
func (h handler) loadProjectChatFocus(ctx context.Context, projectID int64, number *int64, user *User) (*projectChatFocus, error) {
	if number == nil {
		return nil, nil
	}
	item, err := h.repo.GetItemByNumber(ctx, *number, projectID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if item.DeletedAt != nil {
		return nil, nil
	}
	state, err := h.loadItemACLState(ctx, item)
	if err != nil {
		return nil, err
	}
	if !CanView(state, user) {
		return nil, nil
	}
	comments, err := h.repo.ListComments(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	return &projectChatFocus{Item: item, Comments: comments}, nil
}

// ---- 5. asking the model ----

// projectChatContext limits the whole tool loop to maxProjectChatDuration, and to what the
// request has left after keeping projectChatAfterModelReserve for recording the usage and
// storing the answer.
func projectChatContext(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	limit := maxProjectChatDuration
	if deadline, ok := ctx.Deadline(); ok {
		left := time.Until(deadline) - projectChatAfterModelReserve
		if left <= 0 {
			return ctx, func() {}, false
		}
		limit = min(limit, left)
	}
	// The time limit is kept, but the client going away does not stop the chat: closing the
	// panel while the model is working must not drop the question (it is counted either way,
	// and the answer shows up when the chat is opened again).
	chatCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	return chatCtx, cancel, true
}

// projectChatAnswer is the model's final text and what all its calls used.
type projectChatAnswer struct {
	text          string
	inTok, outTok int64
	proposals     []ProjectAIProposalDraft // what the proposal tools accepted
}

// askProjectChat runs the chosen model with the tools and records the usage. On a failure it
// answers the request itself (ok is false) and nothing may be stored.
func (h handler) askProjectChat(chatCtx context.Context, w http.ResponseWriter, stream *projectChatSSE, r *http.Request, projectID int64, user *User, model ProjectChatModel, in projectChatInput, maxModelCalls int) (projectChatAnswer, bool) {
	tools := newProjectToolExecutor(h.repo, projectID, user, in.columns, in.searched, in.searchLabels, in.crossProject, in.projectNames)
	chatTools := projectChatTools(in.crossProject)
	var text string
	var inTok, outTok int64
	var err error
	if stream != nil {
		var delta ProjectChatDeltaFn
		if streamer, ok := model.Chatter.(ProjectChatStreamer); ok {
			delta = func(fragment string) error { return stream.writeDelta(fragment) }
			text, inTok, outTok, err = streamer.ChatWithToolsStreaming(chatCtx, in.system, in.turns, chatTools, tools.Run, maxModelCalls, delta)
		} else {
			text, inTok, outTok, err = model.Chatter.ChatWithTools(chatCtx, in.system, in.turns, chatTools, tools.Run, maxModelCalls)
		}
	} else {
		text, inTok, outTok, err = model.Chatter.ChatWithTools(chatCtx, in.system, in.turns, chatTools, tools.Run, maxModelCalls)
	}
	h.recordProjectChatUsage(r.Context(), err, inTok, outTok, AIChatEstimateInput(in.system, in.turns))
	if failure := classifyProjectChatFailure(chatCtx.Err() != nil, tools.failure(), err); failure != projectChatSucceeded {
		if stream != nil {
			_ = stream.writeFailure(failure)
			if failure == projectChatModelFailed {
				logProjectChatModelFailure(err, model)
			}
		} else {
			writeProjectChatFailure(w, failure, err, model)
		}
		return projectChatAnswer{}, false
	}
	return projectChatAnswer{text: text, inTok: inTok, outTok: outTok, proposals: tools.Proposals()}, true
}

// recordProjectChatUsage records the usage even when the client has gone away: the chat may
// take tens of seconds, and what was spent must be counted either way.
//
// Estimating a failed call is the ProjectChatter's job: inTok and outTok already include its
// estimate for a call that failed without reported usage. estimateInput is only the fallback
// for an implementation that returns a failure with zero tokens all the same; it is not used
// when tokens were reported.
func (h handler) recordProjectChatUsage(ctx context.Context, err error, inTok, outTok int64, estimateInput string) {
	usageCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), projectChatUsageRecordTimeout)
	defer cancel()
	h.applyAIUsageAfterCall(usageCtx, err, inTok, outTok, estimateInput)
}

// projectChatFailure is how a chat ended when it did not end with an answer.
type projectChatFailure int

const (
	projectChatSucceeded   projectChatFailure = iota
	projectChatToolTimeout                    // a tool ran out of time: 502 ai_failed
	projectChatToolFailed                     // a tool's repository read failed: 500 server_error
	projectChatModelFailed                    // the model call failed: 502 ai_failed
)

// classifyProjectChatFailure decides how the chat ended. toolErr is the failure inside a tool,
// chatErr the one of the model call, timedOut whether the chat's time is up. A tool failure
// comes first: a failed lookup must not become an answer ("nothing found"), whatever the
// model call returned after it.
func classifyProjectChatFailure(timedOut bool, toolErr, chatErr error) projectChatFailure {
	switch {
	case toolErr != nil && (timedOut || errors.Is(toolErr, context.DeadlineExceeded) || errors.Is(toolErr, context.Canceled)):
		return projectChatToolTimeout
	case toolErr != nil:
		return projectChatToolFailed
	case chatErr != nil:
		return projectChatModelFailed
	}
	return projectChatSucceeded
}

// msgProjectChatToolTimeout is the 502 text when a project-chat tool hits the deadline.
const msgProjectChatToolTimeout = "検索またはツールの処理が時間切れになりました。横断検索では条件を絞るか、プロジェクト内検索を試してください。"

func aiChatToolTimeout(w http.ResponseWriter) {
	aiChatError(w, http.StatusBadGateway, "ai_failed", msgProjectChatToolTimeout)
}

// writeProjectChatFailure logs and answers a failed chat. Nothing is stored after it.
func writeProjectChatFailure(w http.ResponseWriter, failure projectChatFailure, chatErr error, model ProjectChatModel) {
	switch failure {
	case projectChatToolTimeout:
		slog.Error("project ai chat failed", "kind", "timeout", "stage", "tool")
		aiChatToolTimeout(w)
	case projectChatToolFailed:
		projectChatStorageFailed(w, "tool", chatErr)
	case projectChatModelFailed:
		logProjectChatModelFailure(chatErr, model)
		aiChatFailed(w)
	}
}

// logProjectChatModelFailure says which provider and model failed as well.
func logProjectChatModelFailure(err error, model ProjectChatModel) {
	logChatFailure(err, "provider", model.Provider, "model", model.Model)
}

// projectChatStorageFailed answers a repository failure with the fixed 500.
// Logs stage and MySQL errno only (not err text: it may carry user/model search terms).
func projectChatStorageFailed(w http.ResponseWriter, stage string, err error) {
	logProjectChatStorageFailed(stage, err)
	aiChatServerError(w)
}

func logProjectChatStorageFailed(stage string, err error) {
	attrs := []any{"stage", stage}
	if n, ok := mysqlErrno(err); ok {
		attrs = append(attrs, "mysql_errno", n)
	}
	slog.Error("project ai chat storage failed", attrs...)
}

func mysqlErrno(err error) (uint16, bool) {
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return me.Number, true
	}
	return 0, false
}

// ---- 6. storing and answering ----

// storeProjectChatTurn stores the exchange in the conversation (nil: a new one) and returns
// the conversation it went to. That is a new one too when the intended conversation was
// deleted while the model was working: the answer is paid for and is not dropped. For the same
// reason it is stored even when the client has gone away (it shows up when the chat is opened
// again). When replaceFromMessageID is set, truncate and append run in one transaction
// (ReplaceAndAppendProjectAITurn). It may take projectChatStoreTimeout, which projectChatContext
// keeps free.
func (h handler) storeProjectChatTurn(ctx context.Context, projectID, userID int64, conversation *ProjectAIConversation, turn ProjectAITurn, replaceFromMessageID *int64) (ProjectAIConversation, error) {
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), projectChatStoreTimeout)
	defer cancel()
	if replaceFromMessageID != nil {
		cid := projectChatConversationID(conversation)
		if cid == nil {
			return h.repo.AppendProjectAITurn(storeCtx, projectID, userID, nil, turn)
		}
		return h.repo.ReplaceAndAppendProjectAITurn(storeCtx, projectID, userID, *cid, *replaceFromMessageID, turn)
	}
	return h.repo.AppendProjectAITurn(storeCtx, projectID, userID, projectChatConversationID(conversation), turn)
}

// replyProjectChatTurn answers 200 with the conversation the exchange was stored in and all
// of its messages. When reading them back fails, the answer is built from what is known
// instead; before is the history that belongs to that conversation (projectChatHistoryInStored).
func (h handler) replyProjectChatTurn(w http.ResponseWriter, r *http.Request, projectID, userID int64, stored ProjectAIConversation, before []ProjectAIMessage, turn ProjectAITurn) {
	reply(w, http.StatusOK, h.projectChatTurnPayload(r, projectID, userID, stored, before, turn))
}

func (h handler) replyProjectChatTurnSSE(stream *projectChatSSE, r *http.Request, projectID, userID int64, stored ProjectAIConversation, before []ProjectAIMessage, turn ProjectAITurn) {
	_ = stream.writeDone(h.projectChatTurnPayload(r, projectID, userID, stored, before, turn))
}

func (h handler) projectChatTurnPayload(r *http.Request, projectID, userID int64, stored ProjectAIConversation, before []ProjectAIMessage, turn ProjectAITurn) map[string]any {
	list, err := h.repo.ListProjectAIMessages(r.Context(), projectID, userID, stored.ID)
	if err != nil || len(list) == 0 {
		// Turn is already stored; avoid 500 so clients do not retry and duplicate.
		slog.Error("project ai chat list after append failed", "stage", "list")
		list = unstoredProjectChatTurn(projectID, stored.ID, before, turn)
	}
	return map[string]any{
		"conversation": stored,
		"assistant":    list[len(list)-1],
		"messages":     list,
	}
}

// unstoredProjectChatTurn is the conversation's messages as the client should see them when
// the stored ones cannot be read back: the history from before, the message and the answer.
// The two new ones have no stored id or time; they get distinct negative placeholder ids and
// the id of the conversation they were stored in. No message carries proposals: the stored
// proposals' ids are not known, and one without its id could not be applied (opening the
// conversation again shows them).
func unstoredProjectChatTurn(projectID, conversationID int64, before []ProjectAIMessage, turn ProjectAITurn) []ProjectAIMessage {
	before = withoutProposals(before)
	assistant := ProjectAIMessage{ID: unstoredProjectChatAssistantID, ProjectID: projectID, ConversationID: conversationID, Role: AIRoleAssistant, Body: turn.AssistantBody,
		InputTokens: tokenCountPtr(turn.InputTokens), OutputTokens: tokenCountPtr(turn.OutputTokens)}
	return append(append([]ProjectAIMessage{}, before...),
		ProjectAIMessage{ID: unstoredProjectChatUserID, ProjectID: projectID, ConversationID: conversationID, Role: AIRoleUser, Body: turn.UserBody}, assistant)
}

// withoutProposals is a copy of the messages with their proposals left out.
func withoutProposals(messages []ProjectAIMessage) []ProjectAIMessage {
	out := make([]ProjectAIMessage, len(messages))
	for i, m := range messages {
		m.Proposals = nil
		out[i] = m
	}
	return out
}
