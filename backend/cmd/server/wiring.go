package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"scrumboard/internal/aichat"
	"scrumboard/internal/aiformat"
	"scrumboard/internal/kanban"
	"scrumboard/internal/openaichat"
)

const defaultModel = "claude-haiku-5-5"

// defaultOpenAIModel is OpenAI's small model, as defaultModel is Claude's.
const defaultOpenAIModel = "gpt-6-luna"

// minSchedulerJobTokenBytes is the shortest accepted SCHEDULER_JOB_TOKEN; openssl rand -hex 32 yields 64 bytes.
const minSchedulerJobTokenBytes = 32

// checkSchedulerJobToken stops startup on a weak X-Scheduler-Token secret. Unset or blank is allowed:
// token auth is then off and only an admin session can run the job routes. The message never carries
// the value or its length.
func checkSchedulerJobToken(getenv func(string) string) error {
	token := strings.TrimSpace(getenv("SCHEDULER_JOB_TOKEN"))
	if token == "" || len(token) >= minSchedulerJobTokenBytes {
		return nil
	}
	return fmt.Errorf("SCHEDULER_JOB_TOKEN must be at least %d bytes (unset it to disable token auth)", minSchedulerJobTokenBytes)
}

func anthropicKeyAndModel(getenv func(string) string) (key, model string) {
	return keyAndModel(getenv, "ANTHROPIC", defaultModel)
}

func openAIKeyAndModel(getenv func(string) string) (key, model string) {
	return keyAndModel(getenv, "OPENAI", defaultOpenAIModel)
}

// keyAndModel reads <prefix>_API_KEY and <prefix>_MODEL.
func keyAndModel(getenv func(string) string, prefix, fallback string) (key, model string) {
	// Secrets often come with a trailing newline; sent as is, the key would fail in the HTTP client with no useful message.
	key = strings.TrimSpace(getenv(prefix + "_API_KEY"))
	model = strings.TrimSpace(getenv(prefix + "_MODEL"))
	if model == "" {
		model = fallback
	}
	return key, model
}

// newFormatter returns the Claude-backed formatter, or a nil interface when ANTHROPIC_API_KEY is empty.
// It must return an untyped nil: a typed nil pointer would look configured to the handler.
func newFormatter(getenv func(string) string, opts ...option.RequestOption) kanban.ItemFormatter {
	key, model := anthropicKeyAndModel(getenv)
	if key == "" {
		return nil
	}
	return aiformat.New(key, model, opts...)
}

// newChatter returns the Claude-backed chat client, or a nil interface when ANTHROPIC_API_KEY is empty.
// The returned value also implements kanban.ProjectChatter (the tool loop), so one client serves
// both chats (see projectChatModels).
func newChatter(getenv func(string) string, maxTokens int64, opts ...option.RequestOption) kanban.ItemChatter {
	key, model := anthropicKeyAndModel(getenv)
	if key == "" {
		return nil
	}
	return aichat.New(key, model, maxTokens, opts...)
}

func chatModelNames(first, extra string) []string {
	names := []string{first}
	seen := map[string]bool{first: true}
	for _, raw := range strings.Split(extra, ",") {
		name := strings.TrimSpace(raw)
		if name != "" && !seen[name] {
			names = append(names, name)
			seen[name] = true
		}
	}
	return names
}

func openAIChatModels(getenv func(string) string, key string, maxTokens int64, opts ...openaichat.Option) []kanban.ProjectChatModel {
	_, first := openAIKeyAndModel(getenv)
	var models []kanban.ProjectChatModel
	for _, model := range chatModelNames(first, getenv("OPENAI_CHAT_MODELS")) {
		models = append(models, kanban.ProjectChatModel{Provider: kanban.AIProviderOpenAI, Model: model, Chatter: openaichat.New(key, model, maxTokens, opts...),
			Formatter: aiformat.FromChatter(openaichat.New(key, model, aiformat.MaxOutputTokens, opts...))})
	}
	return models
}

// projectChatModels are the models the project chat offers: Claude when there is a Claude chatter
// (newChatter), and OpenAI when OPENAI_API_KEY is set.
func projectChatModels(getenv func(string) string, claude kanban.ItemChatter, maxTokens int64, claudeOpts []option.RequestOption, opts ...openaichat.Option) []kanban.ProjectChatModel {
	var models []kanban.ProjectChatModel
	if chatter, ok := claude.(kanban.ProjectChatter); ok {
		key, first := anthropicKeyAndModel(getenv)
		for i, model := range chatModelNames(first, getenv("ANTHROPIC_CHAT_MODELS")) {
			if i > 0 {
				chatter = aichat.New(key, model, maxTokens, claudeOpts...)
			}
			// The configured model proofreads as newFormatter does (low effort, output schema). The added
			// ones are only known to take what the chat sends.
			var formatter kanban.ItemFormatter = aiformat.New(key, model, claudeOpts...)
			if i > 0 {
				formatter = aiformat.FromChatter(aichat.New(key, model, aiformat.MaxOutputTokens, claudeOpts...))
			}
			models = append(models, kanban.ProjectChatModel{Provider: kanban.AIProviderClaude, Model: model, Chatter: chatter, Formatter: formatter})
		}
	}
	if key, _ := openAIKeyAndModel(getenv); key != "" && strings.TrimSpace(getenv("OPENAI_CHAT_SECRET")) == "" {
		models = append(models, openAIChatModels(getenv, key, maxTokens, opts...)...)
	}
	return models
}

// buildHandler assembles the API handler. The AI endpoints are only wired up when a key is configured; the keys are never logged.
func buildHandler(repo kanban.Repository, getenv func(string) string, opts ...option.RequestOption) http.Handler {
	limits := kanban.ParseAILimits(getenv)
	handlerOpts := []kanban.Option{kanban.WithGoogleClientID(getenv("GOOGLE_CLIENT_ID"))}
	handlerOpts = append(handlerOpts, kanban.WithGitHubLogin(getenv("GITHUB_OAUTH_CLIENT_ID"), getenv("GITHUB_OAUTH_CLIENT_SECRET")))
	handlerOpts = append(handlerOpts, kanban.WithAppleLogin(kanban.ParseAppleLoginConfig(getenv)))
	handlerOpts = append(handlerOpts, kanban.WithXLogin(getenv("X_LOGIN_CLIENT_ID"), getenv("X_LOGIN_CLIENT_SECRET")))
	if path := strings.TrimSpace(getenv("ANTHROPIC_CHAT_SECRET")); path != "" {
		handlerOpts = append(handlerOpts, kanban.WithClaudeKeyStore(chatSecret{path: path}, func(key string) (kanban.ItemFormatter, kanban.ItemChatter, []kanban.ProjectChatModel) {
			read := func(name string) string {
				switch name {
				case "ANTHROPIC_API_KEY":
					return key
				case "OPENAI_API_KEY":
					return ""
				}
				return getenv(name)
			}
			max := int64(limits.ChatMaxOutputTokens)
			chatter := newChatter(read, max, opts...)
			return newFormatter(read, opts...), chatter, projectChatModels(read, chatter, max, opts)
		}))
	}
	if formatter := newFormatter(getenv, opts...); formatter != nil && strings.TrimSpace(getenv("ANTHROPIC_CHAT_SECRET")) == "" {
		handlerOpts = append(handlerOpts, kanban.WithItemFormatter(formatter))
	}
	chatter := newChatter(getenv, int64(limits.ChatMaxOutputTokens), opts...)
	if strings.TrimSpace(getenv("ANTHROPIC_CHAT_SECRET")) != "" {
		chatter = nil
	}
	if chatter != nil {
		handlerOpts = append(handlerOpts, kanban.WithAIChat(chatter))
	}
	handlerOpts = append(handlerOpts, kanban.WithProjectChatModels(projectChatModels(getenv, chatter, int64(limits.ChatMaxOutputTokens), opts)...))
	if path := strings.TrimSpace(getenv("OPENAI_CHAT_SECRET")); path != "" {
		handlerOpts = append(handlerOpts, kanban.WithOpenAIKeyStore(chatSecret{path: path}, func(key string) []kanban.ProjectChatModel {
			return openAIChatModels(getenv, key, int64(limits.ChatMaxOutputTokens))
		}))
	}
	handlerOpts = append(handlerOpts, kanban.WithAILimits(limits))
	handlerOpts = append(handlerOpts, kanban.WithPublicOrigin(getenv("PUBLIC_ORIGIN")))
	handlerOpts = append(handlerOpts, kanban.WithSchedulerJobToken(strings.TrimSpace(getenv("SCHEDULER_JOB_TOKEN"))))
	firebase := firebasePublicFromEnv(getenv)
	if firebase != nil {
		handlerOpts = append(handlerOpts, kanban.WithFirebasePublicConfig(firebase))
	}
	handlerOpts = append(handlerOpts, kanban.WithSignUp(signUpConfig(getenv, firebase != nil)))
	// Unlike sign-up, a trial needs no later login: it stays available with Firebase.
	handlerOpts = append(handlerOpts, kanban.WithTrial(kanban.ParseTrialConfig(getenv)))
	if projectID := strings.TrimSpace(getenv("FIREBASE_PROJECT_ID")); projectID != "" {
		handlerOpts = append(handlerOpts, kanban.WithFirebaseTokenVerifier(kanban.NewGoogleFirebaseVerifier(projectID)))
	}
	handlerOpts = append(
		handlerOpts,
		kanban.WithPRTitleResolver(kanban.NewPRTitleResolver(nil, getenv("GITHUB_TOKEN"))),
		kanban.WithLinkPreviewResolver(kanban.NewLinkPreviewResolver()),
	)
	handlerOpts = append(handlerOpts, kanban.WithBlobStorage(kanban.NewBlobStorageFromEnv(context.Background(), getenv)))
	return withRouteTimeouts(kanban.NewHandler(repo, handlerOpts...))
}

// signUpConfig is closed when Firebase is configured: the login page then only takes Firebase
// accounts, so people who signed up could not log in.
func signUpConfig(getenv func(string) string, firebase bool) kanban.SignUpConfig {
	cfg := kanban.ParseSignUpConfig(getenv)
	if cfg.Enabled && firebase {
		slog.Warn("SIGNUP_ENABLED ignored; sign-up stays off", "reason", "Firebase login is configured")
		cfg.Enabled = false
	}
	return cfg
}

func firebasePublicFromEnv(getenv func(string) string) *kanban.FirebasePublicConfig {
	apiKey := strings.TrimSpace(getenv("FIREBASE_API_KEY"))
	authDomain := strings.TrimSpace(getenv("FIREBASE_AUTH_DOMAIN"))
	projectID := strings.TrimSpace(getenv("FIREBASE_PROJECT_ID"))
	if apiKey == "" || authDomain == "" || projectID == "" {
		return nil
	}
	return &kanban.FirebasePublicConfig{APIKey: apiKey, AuthDomain: authDomain, ProjectID: projectID}
}

// The server's default read and write deadlines (main.go). An upload POST extends them to
// uploadTimeout, which must be the larger (see TestUploadTimeoutExceedsServerDefaultDeadlines).
const (
	serverReadTimeout  = 60 * time.Second
	serverWriteTimeout = 60 * time.Second
)

// uploadTimeout is the budget of an upload (a video of up to 25 MiB over a slow line): the
// TimeoutHandler of the attachment routes and the server's read/write deadlines of an upload POST.
const uploadTimeout = 150 * time.Second

// withRouteTimeouts limits every request by its route. Attachment upload/DELETE and attachment
// list GET use a 150s TimeoutHandler (uploads of up to 25 MiB; the list and DELETE share it, which
// is harmless). The http.Server's own 60s ReadTimeout/WriteTimeout cannot be extended from inside
// TimeoutHandler (its writer has no Unwrap), so an upload POST gets them extended here, on the
// original writer, before it goes in. Attachment *content* GET skips TimeoutHandler so the body
// streams without buffering (card #188); the handler sets ResponseController deadlines instead.
// The project chat calls the model several times with tool runs in between; other routes keep
// the AI-safe RequestTimeout.
//
// The project chat as a stream (SSE) skips TimeoutHandler too (card #340): its writer buffers the
// whole response and has no Flush, so every delta would arrive together with done. The same
// ProjectChatRequestTimeout is kept as a context deadline instead, so the chat budget
// (projectChatContext: deadline minus the reserve, at most 40s) is the one TimeoutHandler gave.
// What TimeoutHandler added besides the buffer was the 503 body; a stream reports a failure
// after its first write as an error event, and one before it as the handler's own JSON status.
func withRouteTimeouts(inner http.Handler) http.Handler {
	const timeoutMsg = `{"message":"処理がタイムアウトしました。"}`
	defaultTO := http.TimeoutHandler(inner, kanban.RequestTimeout, timeoutMsg)
	attachmentTO := http.TimeoutHandler(inner, uploadTimeout, timeoutMsg)
	projectChatTO := http.TimeoutHandler(inner, kanban.ProjectChatRequestTimeout, timeoutMsg)
	projectChatStreamTO := withContextDeadline(inner, kanban.ProjectChatRequestTimeout)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case isAttachmentContentGET(r), isProjectAIChatImageContentGET(r):
			// No TimeoutHandler: it buffers the whole response in memory.
			inner.ServeHTTP(w, r)
		case isAttachmentHeavyPath(r), isProjectAIChatImageUploadPOST(r):
			if r.Method == http.MethodPost {
				extendUploadDeadlines(w)
			}
			attachmentTO.ServeHTTP(w, r)
		case isProjectAIChatStreamPost(r):
			projectChatStreamTO.ServeHTTP(w, r)
		case isProjectAIChatPost(r):
			projectChatTO.ServeHTTP(w, r)
		default:
			defaultTO.ServeHTTP(w, r)
		}
	})
}

// extendUploadDeadlines moves the connection's read and write deadlines to uploadTimeout from now.
// A writer that cannot (httptest) is ignored; a real failure is logged and the request goes on
// with the server's own deadlines.
func extendUploadDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(uploadTimeout)
	if err := rc.SetReadDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Error("upload SetReadDeadline", "error", err)
	}
	if err := rc.SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Error("upload SetWriteDeadline", "error", err)
	}
}

// withContextDeadline gives each request a context deadline and nothing else. Unlike
// http.TimeoutHandler it passes the ResponseWriter on as it is (it does not buffer or wrap it),
// so Flush and the ResponseController reach the client; it writes no timeout response either.
func withContextDeadline(next http.Handler, d time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// attachmentContentPath is …/attachments/…/content (stream without TimeoutHandler).
func attachmentContentPath(path string) bool {
	return strings.Contains(path, "/attachments/") && strings.HasSuffix(path, "/content")
}

// isAttachmentContentGET is GET …/attachments/…/content (stream without TimeoutHandler).
func isAttachmentContentGET(r *http.Request) bool {
	return r.Method == http.MethodGet && attachmentContentPath(r.URL.Path)
}

func projectAIChatImageContentPath(path string) bool {
	return strings.Contains(path, "/ai-chat-images/") && strings.HasSuffix(path, "/content")
}

func isProjectAIChatImageContentGET(r *http.Request) bool {
	return r.Method == http.MethodGet && projectAIChatImageContentPath(r.URL.Path)
}

// isProjectAIChatImageUploadPOST is multipart image upload (same 60s budget as attachments).
func isProjectAIChatImageUploadPOST(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	path := r.URL.Path
	return strings.Contains(path, "/ai-chat-images") && !strings.HasSuffix(path, "/content")
}

func isAttachmentHeavyPath(r *http.Request) bool {
	path := r.URL.Path
	if !strings.Contains(path, "/attachments") {
		return false
	}
	// Content GET streams without TimeoutHandler; exclude here so case order is not the only guard.
	if attachmentContentPath(path) {
		return false
	}
	return r.Method == http.MethodPost || r.Method == http.MethodGet || r.Method == http.MethodDelete
}

// isProjectAIChatStreamPost is the project chat POST that asks for SSE. What "asks for SSE"
// means is kanban's rule (ProjectChatWantsStream), the one the handler answers by.
func isProjectAIChatStreamPost(r *http.Request) bool {
	return isProjectAIChatPost(r) && kanban.ProjectChatWantsStream(r)
}

// isProjectAIChatPost matches POST /api/projects/{id}/ai-chat only: reading and clearing the
// history do not call the model and keep the default limit.
func isProjectAIChatPost(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	rest, ok := strings.CutPrefix(r.URL.Path, "/api/projects/")
	if !ok {
		return false
	}
	id, ok := strings.CutSuffix(rest, "/ai-chat")
	return ok && id != "" && !strings.Contains(id, "/")
}
