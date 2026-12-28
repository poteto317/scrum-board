package kanban

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type handler struct {
	google              googleAuth
	github              gitHubAuth
	apple               appleAuth
	x                   xAuth
	repo                Repository
	formatter           ItemFormatter
	chatter             ItemChatter
	projectModels       projectChatModels
	openAIStore         AIKeyStore
	claudeClients       func(string) (ItemFormatter, ItemChatter, []ProjectChatModel)
	claudeStore         AIKeyStore
	probeKey            keyProbe
	openAIModels        func(string) []ProjectChatModel
	projectChats        *inFlight[int64]
	slots               chan struct{}
	publicOrigin        string
	firebasePublic      *FirebasePublicConfig
	firebaseVerifier    FirebaseTokenVerifier
	prTitleResolver     *PRTitleResolver
	linkPreviewResolver *LinkPreviewResolver
	// Use prTitlesFor and linkPreviewsFor, which put a resolver and its limit together.
	prTitleLimit, linkTitleLimit *titleFetchLimit
	blobs                        BlobStorage
	rateLimiter                  AIRateLimiter
	// aiDailyLimits is how often a user may use each kind a day (0 = no limit, admins have none).
	aiDailyLimits map[AIDailyKind]int
	// sharedAILimit is AILimits.SelfSignUpPerDay.
	sharedAILimit int
	// memberAdds limits how often a user may add or invite a project member.
	memberAdds    *slidingLimiter
	loginAttempts LoginAttemptLimiter
	// apiKeyAttempts limits API-key failures (same thresholds, separate counters).
	apiKeyAttempts LoginAttemptLimiter
	// firebaseAttempts limits Firebase exchange failures (same thresholds, separate counters).
	firebaseAttempts LoginAttemptLimiter
	// signUpConfig says whether people may create accounts; signUpAttempts limits the login names they
	// ask for in vain per client IP (same thresholds, separate counters).
	signUpConfig   SignUpConfig
	signUpAttempts LoginAttemptLimiter
	signUps        *inFlight[string] // by network
	trialConfig    TrialConfig
	trials         *inFlight[string] // by network
	// schedulerAttempts limits X-Scheduler-Token failures per client IP (same thresholds, separate counters).
	schedulerAttempts LoginAttemptLimiter
	// checkPassword compares a bcrypt hash; injectable so tests can pin "always compare once" (L-085).
	checkPassword func(hash, password string) bool
	// credSuccessCache skips bcrypt after a recent success when the DB hash is unchanged.
	// nil disables the cache (get/put no-ops); NewHandler always installs one.
	credSuccessCache  *credentialSuccessCache
	messageMax        int
	historyTurns      int
	schedulerJobToken string
	attachmentSlots   chan struct{}
	// videoHold bounds the videos held in memory between the read and the end of the write (see
	// getAttachmentContent). nil means no bound (a handler built by hand in a test).
	videoHold chan struct{}
	// attachmentSlotWait is how long GET content may wait for a slot when attachmentSlotWaitSet; unset
	// (the zero value) means the default (see contentSlotWait).
	attachmentSlotWait    time.Duration
	attachmentSlotWaitSet bool
	// clock returns the current time for the decisions made in handler methods (sessions, expiry,
	// password age, rate limits, file names). Repository-layer and Firebase-verifier times are not
	// covered. nil is the production clock, time.Now (see now).
	clock func() time.Time

	// chatMaxOutputTokens is the most output of one chat model call (AI_CHAT_MAX_OUTPUT_TOKENS).
	chatMaxOutputTokens int64

	// etagMemo answers 304 from the board revision without reading the body (see tryRevisionNotModified).
	etagMemo *etagMemo
}

// Option customizes NewHandler without changing the call sites that only need the repository.
type Option func(*handler)

// WithItemFormatter enables POST /api/items/refined. A nil formatter keeps the endpoint answering 503.
func WithItemFormatter(f ItemFormatter) Option {
	return func(h *handler) { h.formatter = f }
}

// WithAIChat enables POST /api/items/.../ai-chat. A nil chatter keeps that POST answering 503.
// A chatter that also implements ProjectChatter is offered in POST /api/projects/{id}/ai-chat as
// Claude too, unless WithProjectChatModels sets that model.
func WithAIChat(c ItemChatter) Option {
	return func(h *handler) {
		h.chatter = c
		if pc, ok := c.(ProjectChatter); ok {
			h.projectModels = h.projectModels.with(ProjectChatModel{Provider: AIProviderClaude, Chatter: pc})
		}
	}
}

// WithPublicOrigin sets the canonical public origin for GET /api/public-config (already normalized).
func WithPublicOrigin(origin string) Option {
	return func(h *handler) { h.publicOrigin = NormalizePublicOrigin(origin) }
}

// WithSignUp opens or closes sign-up (closed by default).
func WithSignUp(cfg SignUpConfig) Option {
	return func(h *handler) { h.signUpConfig = cfg }
}

// WithPRTitleResolver injects PR title resolution for tests; production uses GitHub with optional GITHUB_TOKEN.
func WithPRTitleResolver(r *PRTitleResolver) Option {
	return func(h *handler) { h.prTitleResolver = r }
}

// WithLinkPreviewResolver injects link preview resolution for tests.
// Production NewHandler wires NewLinkPreviewResolver() (SSRF-safe client).
func WithLinkPreviewResolver(r *LinkPreviewResolver) Option {
	return func(h *handler) { h.linkPreviewResolver = r }
}

// WithBlobStorage injects attachment object storage (Memory in tests, GCS in production).
func WithBlobStorage(store BlobStorage) Option {
	return func(h *handler) { h.blobs = store }
}

// WithAILimits applies message/history caps and the daily limits, and installs a sliding rate limiter from RatePerMinute (0 = off).
// ChatMaxOutputTokens is applied by wiring at aichat.New (the handler does not own the chatter client);
// the handler keeps it too, to estimate how many project chat model calls the credit left allows.
// If both WithAILimits and WithAIRateLimiter are used, pass WithAIRateLimiter after this so the custom limiter wins.
func WithAILimits(l AILimits) Option {
	return func(h *handler) {
		if l.MessageMax >= 1 {
			h.messageMax = l.MessageMax
		}
		if l.HistoryTurns >= 1 {
			h.historyTurns = l.HistoryTurns
		}
		if l.ChatMaxOutputTokens >= 1 {
			h.chatMaxOutputTokens = int64(l.ChatMaxOutputTokens)
		}
		h.rateLimiter = NewSlidingAIRateLimiter(l.RatePerMinute)
		h.aiDailyLimits, h.sharedAILimit = l.perDay(), l.SelfSignUpPerDay
	}
}

// WithAIRateLimiter injects a custom limiter (tests). Nil keeps the current limiter.
// Place after WithAILimits when both are used.
func WithAIRateLimiter(l AIRateLimiter) Option {
	return func(h *handler) {
		if l != nil {
			h.rateLimiter = l
		}
	}
}

// WithLoginAttemptLimiter injects a custom login failure limiter (tests). Nil keeps the current limiter.
func WithLoginAttemptLimiter(l LoginAttemptLimiter) Option {
	return func(h *handler) {
		if l != nil {
			h.loginAttempts = l
		}
	}
}

// WithAPIKeyAttemptLimiter injects a custom API-key failure limiter (tests). Nil keeps the current limiter.
func WithAPIKeyAttemptLimiter(l LoginAttemptLimiter) Option {
	return func(h *handler) {
		if l != nil {
			h.apiKeyAttempts = l
		}
	}
}

// WithSchedulerAttemptLimiter injects a custom scheduler-token failure limiter (tests). Nil keeps the current limiter.
func WithSchedulerAttemptLimiter(l LoginAttemptLimiter) Option {
	return func(h *handler) {
		if l != nil {
			h.schedulerAttempts = l
		}
	}
}

// WithFirebaseAttemptLimiter injects a custom Firebase-exchange failure limiter (tests).
func WithFirebaseAttemptLimiter(l LoginAttemptLimiter) Option {
	return func(h *handler) {
		if l != nil {
			h.firebaseAttempts = l
		}
	}
}

// WithFirebasePublicConfig sets the optional firebase block on GET /api/public-config.
// Pass nil (or incomplete) to omit the key.
func WithFirebasePublicConfig(cfg *FirebasePublicConfig) Option {
	return func(h *handler) {
		if cfg == nil || cfg.APIKey == "" || cfg.AuthDomain == "" || cfg.ProjectID == "" {
			h.firebasePublic = nil
			return
		}
		cp := *cfg
		h.firebasePublic = &cp
	}
}

// WithFirebaseTokenVerifier injects ID-token verification for POST /api/auth/firebase.
// Nil means the exchange endpoint answers 503.
func WithFirebaseTokenVerifier(v FirebaseTokenVerifier) Option {
	return func(h *handler) { h.firebaseVerifier = v }
}

// withPasswordChecker replaces the bcrypt comparison (package tests only). Nil keeps the current checker.
func withPasswordChecker(f func(hash, password string) bool) Option {
	return func(h *handler) {
		if f != nil {
			h.checkPassword = f
		}
	}
}

// WithSchedulerJobToken sets the shared secret for Cloud Scheduler job POSTs (X-Scheduler-Token).
func WithSchedulerJobToken(token string) Option {
	return func(h *handler) { h.schedulerJobToken = token }
}

// WithAttachmentConcurrency caps concurrent attachment upload/content handlers (tests). n < 1 uses attachmentMaxConcurrent.
func WithAttachmentConcurrency(n int) Option {
	return func(h *handler) {
		if n < 1 {
			n = attachmentMaxConcurrent
		}
		h.attachmentSlots = make(chan struct{}, n)
	}
}

// withVideoHoldLimit sets how many videos may be held in memory at once (tests; n < 1 uses maxHeldVideos).
func withVideoHoldLimit(n int) Option {
	return func(h *handler) {
		if n < 1 {
			n = maxHeldVideos
		}
		h.videoHold = make(chan struct{}, n)
	}
}

// WithAttachmentSlotWait sets how long GET content waits for a free attachment slot (tests).
// d <= 0 means do not wait: respond 503 at once when every slot is busy.
func WithAttachmentSlotWait(d time.Duration) Option {
	return func(h *handler) {
		h.attachmentSlotWait, h.attachmentSlotWaitSet = d, true
	}
}

// WithClock replaces the clock used by handler methods (tests). The repository layer keeps its own
// time. A nil clock is ignored and keeps time.Now.
func WithClock(clock func() time.Time) Option {
	return func(h *handler) {
		if clock != nil {
			h.clock = clock
		}
	}
}

// now is the handler's current time. The zero value of clock is time.Now, so a handler built
// directly (handler{repo: repo}) behaves like production.
func (h handler) now() time.Time {
	if h.clock == nil {
		return time.Now()
	}
	return h.clock()
}

func NewHandler(repo Repository, opts ...Option) http.Handler {
	h := handler{
		repo:          repo,
		probeKey:      newKeyProbe(nil),
		slots:         make(chan struct{}, maxConcurrentFormats),
		projectChats:  newInFlight[int64](),
		blobs:         UnavailableBlobStorage{},
		rateLimiter:   NewNoopAIRateLimiter(),
		loginAttempts: NewMemoryLoginAttemptLimiter(),
		memberAdds:    newSlidingLimiter(memberAddsPerHour, time.Hour),

		prTitleLimit:   newPRTitleFetchLimit(),
		linkTitleLimit: newTitleFetchLimit("link"),

		apiKeyAttempts:    NewMemoryLoginAttemptLimiter(),
		firebaseAttempts:  NewMemoryLoginAttemptLimiter(),
		schedulerAttempts: NewMemoryLoginAttemptLimiter(),
		signUpAttempts:    NewMemoryLoginAttemptLimiter(),
		signUps:           newInFlight[string](),
		trials:            newInFlight[string](),
		checkPassword:     CheckPassword,
		credSuccessCache:  newCredentialSuccessCache(),
		messageMax:        maxAIChatMessageLen,
		historyTurns:      maxAIChatHistoryTurns,
		schedulerJobToken: HandlerTestSchedulerToken,
		attachmentSlots:   make(chan struct{}, attachmentMaxConcurrent),
		videoHold:         make(chan struct{}, maxHeldVideos),
		// prTitleResolver / linkPreviewResolver nil by default so unit tests do not hit the network;
		// wire in production via WithPRTitleResolver / WithLinkPreviewResolver.
	}
	h.chatMaxOutputTokens = int64(DefaultAIChatMaxOutputTokens)
	h.aiDailyLimits, h.sharedAILimit = DefaultAILimits().perDay(), DefaultAILimits().SelfSignUpPerDay
	h.etagMemo = newETagMemo()
	for _, opt := range opts {
		opt(&h)
	}
	secured := h.withRevisionBump(h.withOriginGuard(h.withSessionAuth(routes(h))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		secured.ServeHTTP(w, r.WithContext(withProjectAccess(r.Context(), projectAccess{})))
	})
}

// routeRegistrar is what the route registration needs from a mux. Production passes the real
// *http.ServeMux; a test passes a recorder to list the registered routes.
type routeRegistrar interface {
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// routes returns the ServeMux with every API route registered. It is separate from NewHandler so a
// test can ask the real router which pattern a request matches.
func routes(h handler) *http.ServeMux {
	mux := http.NewServeMux()
	registerAllRoutes(projectKeyRoutes{mux}, h)
	return mux
}

// registerAllRoutes registers every API route on mux: each feature file owns its registerXxxRoutes.
func registerAllRoutes(mux routeRegistrar, h handler) {
	registerSystemRoutes(mux, h)
	registerBoardRoutes(mux, h)
	registerItemRoutes(mux, h)
	registerAuthRoutes(mux, h)
	registerTrialRoutes(mux, h)
	registerGoogleRoutes(mux, h)
	registerGitHubRoutes(mux, h)
	registerAppleRoutes(mux, h)
	registerXRoutes(mux, h)
	registerAPIKeyRoutes(mux, h)
	registerUserRoutes(mux, h)
	registerProjectAIChatRoutes(mux, h)
	registerProjectAIImageRoutes(mux, h)
	registerProjectAIConversationRoutes(mux, h)
	registerProjectAIProposalRoutes(mux, h)
	registerProjectRoutes(mux, h)
	registerProjectMemberRoutes(mux, h)
	registerProjectInvitationRoutes(mux, h)
	registerSprintRoutes(mux, h)
	registerCoverageRoutes(mux, h)
	registerCodeLineRoutes(mux, h)
	registerPerfRoutes(mux, h)
	registerArchiveRoutes(mux, h)
	registerCommentRoutes(mux, h)
	registerItemAIChatRoutes(mux, h)
	registerAICreditRoutes(mux, h)
	registerSecurityAuditRoutes(mux, h)
	registerAttachmentRoutes(mux, h)
	registerAttachmentFromAIChatRoutes(mux, h)
	registerTrashRoutes(mux, h)
	registerSessionRoutes(mux, h)
	registerRecurringRoutes(mux, h)
	registerCommandTemplateRoutes(mux, h)
	registerLabelRoutes(mux, h)
	registerItemTemplateRoutes(mux, h)
	registerRoadmapRoutes(mux, h)
	registerLinkRoutes(mux, h)
	registerListFilterRoutes(mux, h)
	registerHeaderMenuRoutes(mux, h)
	registerWeeklyReportRoutes(mux, h)
}

func (h handler) backlog(w http.ResponseWriter, r *http.Request) {
	ticket, done := h.tryRevisionNotModified(w, r)
	if done {
		return
	}
	cards, e := h.backlogForRequest(r)
	if e != nil {
		fail(w, e)
		return
	}
	userPtr := requestUserPtr(r)
	filtered, err := h.filterBoardItems(r.Context(), cards, userPtr)
	if err != nil {
		fail(w, err)
		return
	}
	ticket.remember(replyJSONWithETag(w, r, map[string]any{"items": listPreviewItemDTOs(filtered)}))
}

func (h handler) reorderBacklog(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemIDs []int64 `json:"itemIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := validateBacklogOrder(in.ItemIDs); err != nil {
		fail(w, err)
		return
	}
	userPtr := requestUserPtr(r)
	expanded, byID, err := h.expandBacklogWithHidden(r.Context(), in.ItemIDs, userPtr)
	if err != nil {
		fail(w, err)
		return
	}
	if !h.requireEditOnLoadedItems(w, userPtr, byID, in.ItemIDs) {
		return
	}
	// The repository returns only the cards whose position changed; the client merges them into its list.
	cards, err := h.repo.ReorderBacklog(r.Context(), expanded)
	if err != nil {
		fail(w, err)
		return
	}
	filtered, err := h.filterBoardItems(r.Context(), cards, userPtr)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]any{"items": listPreviewItemDTOs(filtered)})
}

func (h handler) board(w http.ResponseWriter, r *http.Request) {
	ticket, done := h.tryRevisionNotModified(w, r)
	if done {
		return
	}
	b, e := h.boardForRequest(r)
	if e != nil {
		fail(w, e)
		return
	}
	userPtr := requestUserPtr(r)
	filtered, err := h.filterBoardItems(r.Context(), b.Items, userPtr)
	if err != nil {
		fail(w, err)
		return
	}
	b.Items = filtered
	if pid := scopedProjectID(r.Context()); pid != 0 {
		// A key of one project does not tell which project its owner is looking at.
		b.Settings.ActiveProjectID = pid
	}
	ticket.remember(replyJSONWithETag(w, r, boardResponse(b)))
}

// boardMeta returns columns and resolved settings without items (no per-item ACL applies).
func (h handler) boardMeta(w http.ResponseWriter, r *http.Request) {
	ticket, done := h.tryRevisionNotModified(w, r)
	if done {
		return
	}
	meta, err := h.boardMetaForRequest(r)
	if err != nil {
		fail(w, err)
		return
	}
	ticket.remember(replyJSONWithETag(w, r, meta))
}

func (h handler) boardMetaForRequest(r *http.Request) (BoardMeta, error) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		return BoardMeta{}, err
	}
	if scoped {
		return h.repo.BoardMetaForProject(r.Context(), pid)
	}
	return h.repo.BoardMeta(r.Context())
}

func (h handler) boardForRequest(r *http.Request) (Board, error) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		return Board{}, err
	}
	if scoped {
		return h.repo.BoardForProject(r.Context(), pid)
	}
	return h.repo.Board(r.Context())
}

func (h handler) backlogForRequest(r *http.Request) ([]Item, error) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		return nil, err
	}
	if scoped {
		return h.repo.BacklogForProject(r.Context(), pid)
	}
	return h.repo.Backlog(r.Context())
}

// optionalQueryProjectID parses ?projectId=. ok is false when the query is omitted.
func optionalQueryProjectID(r *http.Request) (projectID int64, ok bool, err error) {
	values, exists := r.URL.Query()["projectId"]
	if !exists {
		return 0, false, nil
	}
	if len(values) != 1 {
		return 0, false, ErrProject
	}
	pid, parseErr := strconv.ParseInt(values[0], 10, 64)
	if parseErr != nil || pid <= 0 {
		return 0, false, ErrProject
	}
	return pid, true, nil
}

// usableQueryProjectID is the project of ?projectId=; ok is false when it is omitted. A project the
// caller may not use is ErrProject, like one that does not exist.
func (h handler) usableQueryProjectID(r *http.Request) (projectID int64, ok bool, err error) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil || !scoped {
		return 0, false, err
	}
	projects, err := h.repo.ListProjects(r.Context())
	if err != nil {
		return 0, false, err
	}
	if !projectIDExists(projects, pid) {
		return 0, false, ErrProject
	}
	return pid, true, nil
}

// resolveQueryProjectID is the project of ?projectId=. Without it the active project is used, which
// is 0 for a caller without any project. A project the caller may not use is ErrProject.
func (h handler) resolveQueryProjectID(r *http.Request) (int64, error) {
	pid, scoped, err := h.usableQueryProjectID(r)
	if err != nil || scoped {
		return pid, err
	}
	return h.activeProjectForByNumber(r.Context())
}

// queryProjectID requires ?projectId= to be a positive id. It answers 400 itself.
// It does not check that the project exists.
func queryProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		invalid(w, "projectId は正の整数で指定してください。")
		return 0, false
	}
	if !scoped {
		invalid(w, "projectId を指定してください。")
		return 0, false
	}
	return pid, true
}

// requireQueryProjectID requires ?projectId= to name an existing project. It answers 400 or 404 itself.
func (h handler) requireQueryProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	pid, ok := queryProjectID(w, r)
	if !ok {
		return 0, false
	}
	projects, listErr := h.repo.ListProjects(r.Context())
	if listErr != nil {
		fail(w, listErr)
		return 0, false
	}
	if !projectIDExists(projects, pid) {
		failProject(w, ErrNotFound)
		return 0, false
	}
	return pid, true
}

func (h handler) updateBoardSettings(w http.ResponseWriter, r *http.Request) {
	var in BoardSettingsPatch
	if !decode(w, r, &in) {
		return
	}
	if in.CardLayout == nil && in.MobileBoardColumnID == nil && in.ActiveProjectID == nil && in.PasswordMaxAgeDays == nil {
		invalid(w, "cardLayout、mobileBoardColumnId、activeProjectId、passwordMaxAgeDays のいずれかを指定してください。")
		return
	}
	if in.PasswordMaxAgeDays != nil {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		if *in.PasswordMaxAgeDays < 0 {
			invalid(w, "passwordMaxAgeDays は 0 以上を指定してください。")
			return
		}
	}
	if in.CardLayout != nil {
		if *in.CardLayout != CardLayoutPack && *in.CardLayout != CardLayoutFree {
			invalid(w, "cardLayout は pack または free を指定してください。")
			return
		}
	}
	if in.MobileBoardColumnID != nil && *in.MobileBoardColumnID <= 0 {
		invalid(w, "mobileBoardColumnId は存在する列の ID を指定してください。")
		return
	}
	if in.ActiveProjectID != nil && *in.ActiveProjectID <= 0 {
		invalid(w, "activeProjectId は正のプロジェクト ID を指定してください。")
		return
	}
	projectID, _, err := h.usableQueryProjectID(r)
	if err != nil {
		fail(w, err)
		return
	}
	settings, items, err := h.repo.PatchBoardSettings(r.Context(), in, projectID)
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"settings": settings}
	if items != nil {
		filtered, ferr := h.filterBoardItems(r.Context(), items, requestUserPtr(r))
		if ferr != nil {
			fail(w, ferr)
			return
		}
		out["items"] = filtered
	}
	reply(w, 200, out)
}
func (h handler) getItem(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	ticket, done := h.tryRevisionNotModified(w, r)
	if done {
		return
	}
	c, e := h.repo.GetItem(r.Context(), n)
	if e != nil {
		fail(w, e)
		return
	}
	_, userPtr, okView := h.requireView(w, r, c)
	if !okView {
		return
	}
	if err := h.enrichItemForReply(r.Context(), &c, userPtr); err != nil {
		fail(w, err)
		return
	}
	attachPRTitles(r.Context(), h.prTitlesFor(r), &c)
	ticket.remember(replyJSONWithETag(w, r, c))
}
func (h handler) activeProjectForByNumber(ctx context.Context) (int64, error) {
	return h.repo.ActiveProjectID(ctx)
}

func (h handler) resolveByNumberProjectID(r *http.Request) (int64, error) {
	return h.resolveByNumberProjectIDWith(r, func(ctx context.Context, id int64) (bool, error) {
		projects, err := h.repo.ListProjects(ctx)
		if err != nil {
			return false, err
		}
		return projectIDExists(projects, id), nil
	})
}

// resolveByNumberProjectIDWith shares the projectId query contract (count / non-int / missing → ErrProject).
// Existence is supplied by the caller (ListProjects vs ProjectExists).
func (h handler) resolveByNumberProjectIDWith(r *http.Request, projectExists func(context.Context, int64) (bool, error)) (int64, error) {
	ctx := r.Context()
	if values, exists := r.URL.Query()["projectId"]; exists {
		if len(values) != 1 {
			return 0, ErrProject
		}
		pid, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil || pid <= 0 {
			return 0, ErrProject
		}
		ok, err := projectExists(ctx, pid)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, ErrProject
		}
		return pid, nil
	}
	return h.activeProjectForByNumber(ctx)
}

func (h handler) getItemByNumber(w http.ResponseWriter, r *http.Request) {
	n, ok := taskNumber(w, r)
	if !ok {
		return
	}
	// Before resolveByNumberProjectID: that reads the project list or the active project.
	ticket, done := h.tryRevisionNotModified(w, r)
	if done {
		return
	}
	pid, err := h.resolveByNumberProjectID(r)
	if err != nil {
		fail(w, err)
		return
	}
	card, err := h.repo.GetItemByNumber(r.Context(), n, pid)
	if err != nil {
		fail(w, err)
		return
	}
	_, userPtr, okView := h.requireView(w, r, card)
	if !okView {
		return
	}
	if err := h.enrichItemForReply(r.Context(), &card, userPtr); err != nil {
		fail(w, err)
		return
	}
	attachPRTitles(r.Context(), h.prTitlesFor(r), &card)
	ticket.remember(replyJSONWithETag(w, r, card))
}
func (h handler) batchPRTitles(w http.ResponseWriter, r *http.Request) {
	user, ok := requireUser(w, r)
	if !ok {
		return
	}
	userPtr := &user
	var in struct {
		URLs []string `json:"urls"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.URLs) > maxPRTitleBatch {
		invalid(w, "一度に解決できるPR URLは50件までです。")
		return
	}
	titles := make(map[string]string, len(in.URLs))
	// Access is one batched DB lookup; GitHub runs only for allowed URLs.
	var candidates []string
	seen := make(map[string]struct{}, len(in.URLs))
	for _, raw := range in.URLs {
		url := strings.TrimSpace(raw)
		if url == "" || !validPRURL(url) {
			continue
		}
		if _, ok := seen[url]; ok {
			continue
		}
		seen[url] = struct{}{}
		candidates = append(candidates, url)
	}
	allowedMap, err := h.repo.UserCanResolvePRURLs(r.Context(), userPtr, candidates)
	if err != nil {
		fail(w, err)
		return
	}
	var allowedURLs []string
	for _, url := range candidates {
		if allowedMap[url] {
			allowedURLs = append(allowedURLs, url)
			continue
		}
		titles[url] = FallbackPRTitle(url)
	}
	for i, label := range h.prTitlesFor(r).labels(r.Context(), allowedURLs) {
		titles[allowedURLs[i]] = label
	}
	reply(w, 200, map[string]map[string]string{"titles": titles})
}
func (h handler) createColumn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if !validColumnName(in.Name) {
		invalid(w, "列名は1〜60文字で入力してください。")
		return
	}
	projectID, err := h.resolveQueryProjectID(r)
	if err != nil {
		fail(w, err)
		return
	}
	c, e := h.repo.CreateColumn(r.Context(), projectID, in.Name)
	if e != nil {
		fail(w, e)
		return
	}
	reply(w, 201, c)
}

func (h handler) reorderColumns(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID *int64  `json:"projectId"`
		ColumnIDs []int64 `json:"columnIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := validateColumnOrder(in.ColumnIDs); err != nil {
		fail(w, err)
		return
	}
	var projectID int64
	var err error
	if in.ProjectID != nil {
		projectID = *in.ProjectID
	} else if projectID, err = h.repo.ActiveProjectID(r.Context()); err != nil {
		fail(w, err)
		return
	}
	cols, err := h.repo.ReorderColumns(r.Context(), projectID, in.ColumnIDs)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string][]Column{"columns": cols})
}

func (h handler) reorderItems(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Columns []ItemColumnOrder `json:"columns"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := validateItemOrder(in.Columns); err != nil {
		fail(w, err)
		return
	}
	userPtr := requestUserPtr(r)
	expanded, submitted, byID, err := h.expandItemOrdersWithHidden(r.Context(), in.Columns, userPtr)
	if err != nil {
		fail(w, err)
		return
	}
	if !h.requireEditOnLoadedItems(w, userPtr, byID, submitted) {
		return
	}
	cards, err := h.repo.ReorderItems(r.Context(), expanded)
	if err != nil {
		fail(w, err)
		return
	}
	filtered, err := h.filterBoardItems(r.Context(), cards, userPtr)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string][]Item{"items": filtered})
}
func (h handler) createItem(w http.ResponseWriter, r *http.Request) {
	var in ItemInput
	if !decode(w, r, &in) {
		return
	}
	if pid := scopedProjectID(r.Context()); pid != 0 {
		if in.ProjectID != nil && *in.ProjectID != pid {
			reply(w, 403, map[string]string{"message": msgForbidden})
			return
		}
		in.ProjectID = &pid
	}
	if !h.prepareCreateItemTemplate(w, r, &in) {
		return
	}
	var valid, ok bool
	in.PRURLs, valid = normalizePRURLs(in.PRURLs)
	if !valid {
		invalid(w, msgInvalidPRURL)
		return
	}
	in.RelatedItems, valid = normalizeRelatedItems(in.RelatedItems)
	if !valid {
		invalid(w, msgInvalidRelated)
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if !validTitle(in.Title) || !validDescription(in.Description) || in.ColumnID <= 0 {
		invalid(w, msgInvalidNewItem)
		return
	}
	if in.ProjectID != nil && *in.ProjectID <= 0 {
		invalid(w, msgInvalidProject)
		return
	}
	assignee, assigneeOK := NormalizeAssignee(in.Assignee)
	if !assigneeOK {
		invalid(w, msgInvalidAssignee)
		return
	}
	in.Assignee = assignee
	closeReason, closeOK := NormalizeCloseReason(in.CloseReason)
	if !closeOK {
		invalid(w, msgInvalidCloseReason)
		return
	}
	in.CloseReason = closeReason
	if !validDescription(in.Solution) {
		invalid(w, msgInvalidSolution)
		return
	}
	if in.RelatedItems, ok = h.relatedItemsToSave(w, r, nil, in.RelatedItems); !ok {
		return
	}
	labelIDs, _, labelErr := parseItemLabelIDs(in.LabelIDsRaw)
	if labelErr != "" {
		invalid(w, labelErr)
		return
	}
	in.LabelIDs = labelIDs
	if u, ok := CurrentUser(r.Context()); ok {
		id := u.ID
		in.CreatedByUserID = &id
	}
	c, e := h.repo.CreateItem(r.Context(), in)
	if e != nil {
		fail(w, e)
		return
	}
	if err := h.enrichItemForReply(r.Context(), &c, requestUserPtr(r)); err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, c)
}
func (h handler) updateItem(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	var body itemPatchBody
	if !decode(w, r, &body) {
		return
	}
	if body.hasAccessKeys() {
		invalid(w, msgAccessNotHere)
		return
	}
	existing, err := h.repo.GetItem(r.Context(), n)
	if err != nil {
		fail(w, err)
		return
	}
	if _, ok := h.requireActiveEdit(w, r, existing); !ok {
		return
	}
	p, msg := parseItemPatch(body)
	if pid := scopedProjectID(r.Context()); pid != 0 && p.ProjectID != nil && *p.ProjectID != pid {
		reply(w, 403, map[string]string{"message": msgForbidden})
		return
	}
	// The peer check needs the store, so it runs here, before any message about a later field.
	if p.RelatedItems != nil {
		related, ok := h.relatedItemsToSave(w, r, existing.RelatedItems, *p.RelatedItems)
		if !ok {
			return
		}
		p.RelatedItems = &related
	}
	if msg != "" {
		invalid(w, msg)
		return
	}
	if err := h.requireAgentAssignee(r, existing, p); err != nil {
		fail(w, err)
		return
	}
	c, e := h.repo.UpdateItem(r.Context(), n, p)
	if e != nil {
		fail(w, e)
		return
	}
	if err := h.enrichItemForReply(r.Context(), &c, requestUserPtr(r)); err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, c)
}
func (h handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	existing, err := h.repo.GetItem(r.Context(), n)
	if err != nil {
		fail(w, err)
		return
	}
	if _, ok := h.requireActiveEdit(w, r, existing); !ok {
		return
	}
	if e := h.repo.DeleteItem(r.Context(), n); e != nil {
		fail(w, e)
		return
	}
	w.WriteHeader(204)
}

// registerSystemRoutes registers the health and public-config routes.
func registerSystemRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/public-config", h.publicConfig)
}

// registerBoardRoutes registers the board, backlog and column routes.
func registerBoardRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/todo-count", h.todoCount)
	mux.HandleFunc("GET /api/board", h.board)
	mux.HandleFunc("GET /api/board/meta", h.boardMeta)
	mux.HandleFunc("PATCH /api/board/settings", h.updateBoardSettings)
	mux.HandleFunc("GET /api/backlog", h.backlog)
	mux.HandleFunc("PUT /api/backlog/order", h.reorderBacklog)
	mux.HandleFunc("POST /api/columns", h.createColumn)
	mux.HandleFunc("PUT /api/columns/order", h.reorderColumns)
}

// registerItemRoutes registers the item (create, read, update, delete, order, status, assignee, ACL, refined) routes.
func registerItemRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/item-titles", h.itemTitles)
	mux.HandleFunc("PUT /api/items/order", h.reorderItems)
	mux.HandleFunc("POST /api/item-search", h.searchItems)
	mux.HandleFunc("POST /api/items", h.createItem)
	mux.HandleFunc("POST /api/items/proofread", h.proofreadItem)
	mux.HandleFunc("POST /api/items/refined", h.createRefinedItem)
	mux.HandleFunc("GET /api/items/{id}", h.getItem)
	mux.HandleFunc("GET /api/items/by-number/{number}", h.getItemByNumber)
	mux.HandleFunc("PATCH /api/items/{id}", h.updateItem)
	mux.HandleFunc("PATCH /api/items/{id}/acl", h.patchItemACL)
	mux.HandleFunc("PATCH /api/items/by-number/{number}/status", h.changeStatusByNumber)
	mux.HandleFunc("PATCH /api/items/by-number/{number}/assignee", h.changeAssigneeByNumber)
	mux.HandleFunc("DELETE /api/items/{id}", h.deleteItem)
	mux.HandleFunc("POST /api/items/{id}/restore", h.restoreItem)
}
