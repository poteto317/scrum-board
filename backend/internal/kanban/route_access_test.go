package kanban

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// routeAccess says whose data a route touches. Project membership has to be enforced on every
// routeProject route.
// Admins and jobs work on every project, so a route only they may use is routeAdmin or routeJob
// even when it touches project data.
type routeAccess string

const (
	routePublic  routeAccess = "public"  // answers without a login
	routeJob     routeAccess = "job"     // scheduler token or admin session; works on every project
	routeAdmin   routeAccess = "admin"   // admins only
	routeSelf    routeAccess = "self"    // only the caller's own account
	routeShared  routeAccess = "shared"  // one copy for the whole workspace; may still name projects
	routeProject routeAccess = "project" // reads or writes project data, or switches the project in use
)

// routeAccessTable classifies every registered route. A new route fails TestEveryRouteIsClassified
// until it is added here, so nobody adds one without deciding who may use it.
var routeAccessTable = map[routeAccess][]string{
	routePublic: {
		"GET /api/auth/apple/callback",
		"GET /api/auth/apple/start",
		"GET /api/auth/github/callback",
		"GET /api/auth/github/start",
		"GET /api/auth/google/challenge",
		"GET /api/auth/x/callback",
		"GET /api/auth/x/start",
		"GET /api/health",
		"GET /api/public-config",
		"POST /api/auth/firebase",
		"POST /api/auth/google",
		"POST /api/auth/login",
		"POST /api/auth/logout",
		"POST /api/auth/signup",
		"POST /api/auth/trial",
	},
	routeJob: {
		"POST /api/ai-chat-images/purge",
		"POST /api/archive/auto-archive",
		"POST /api/recurring/run",
		"POST /api/sessions/purge",
		"POST /api/sprints/run-weekly",
		"POST /api/trash/purge",
		"POST /api/trials/purge",
	},
	routeAdmin: {
		"GET /api/ai/usage",
		"DELETE /api/command-templates/{id}",
		"DELETE /api/item-templates/{id}",
		"GET /api/security-audit",
		"PATCH /api/command-templates/{id}",
		"PATCH /api/item-templates/{id}",
		"PATCH /api/users/{id}",
		"POST /api/admin/repair-doubled-text",
		"POST /api/command-templates",
		"POST /api/command-templates/apply-to-all-items",
		"POST /api/item-templates",
		"POST /api/users",
		"PUT /api/ai/credits",
		"GET /api/ai/claude-key", "GET /api/ai/openai-key", "PUT /api/ai/claude-key", "PUT /api/ai/openai-key",
		"PUT /api/command-template-defaults",
		"PUT /api/item-templates/order",
	},
	routeSelf: {
		"DELETE /api/users/me/api-keys/{id}",
		"GET /api/auth/me",
		"GET /api/invitations",
		"GET /api/users/me/api-keys",
		"GET /api/users/me/apple",
		"GET /api/users/me/github",
		"GET /api/users/me/google",
		"GET /api/users/me/x",
		"GET /api/weekly-reports",
		"POST /api/auth/change-password",
		"POST /api/auth/logout-all",
		"POST /api/invitations/{id}/accept",
		"POST /api/invitations/{id}/decline",
		"POST /api/users/me/api-keys",
		"POST /api/users/me/apple/start",
		"POST /api/users/me/github/start",
		"POST /api/users/me/google",
		"POST /api/users/me/x/start",
		"PUT /api/ai/chat-models",
		"PUT /api/weekly-reports",
	},
	routeShared: {
		"GET /api/ai/credits",
		"GET /api/command-template-defaults",
		"GET /api/command-templates",
		"GET /api/users",
		"POST /api/items/proofread",
		"POST /api/link-previews",
		"PUT /api/columns/order",
	},
	routeProject: {
		"DELETE /api/code-line-records/{id}",
		"DELETE /api/coverage-records/{id}",
		"DELETE /api/items/by-number/{number}/ai-chat",
		"DELETE /api/items/by-number/{number}/attachments/{id}",
		"DELETE /api/items/by-number/{number}/comments/{id}",
		"DELETE /api/items/{id}",
		"DELETE /api/labels/{id}",
		"DELETE /api/perf-records/{id}",
		"DELETE /api/projects/{id}",
		"DELETE /api/projects/{id}/ai-chat",
		"DELETE /api/projects/{id}/ai-conversations/{cid}",
		"DELETE /api/projects/{id}/members/{userId}",
		"DELETE /api/recurring-rules/{id}",
		"DELETE /api/sprints/{id}",
		"DELETE /api/trash/{id}",
		"GET /api/archive",
		"GET /api/backlog",
		"GET /api/board",
		"GET /api/code-line-records",
		"GET /api/coverage-records",
		"GET /api/coverage-records/{id}",
		"GET /api/header-menu",
		"GET /api/item-templates",
		"GET /api/item-titles",
		"GET /api/items/by-number/{number}",
		"GET /api/items/by-number/{number}/ai-chat",
		"GET /api/items/by-number/{number}/attachments",
		"GET /api/items/by-number/{number}/attachments/{id}/content",
		"GET /api/items/by-number/{number}/command-templates",
		"GET /api/items/by-number/{number}/comments",
		"GET /api/items/by-number/{number}/history",
		"GET /api/items/{id}",
		"GET /api/labels",
		"GET /api/board/meta",
		"GET /api/list-filter",
		"GET /api/perf-records",
		"GET /api/perf-records/{id}",
		"GET /api/projects",
		"GET /api/projects/{id}/ai-chat",
		"GET /api/projects/{id}/invitations",
		"POST /api/projects/{id}/invitations",
		"DELETE /api/projects/{id}/invitations/{invitationId}",
		"GET /api/projects/{id}/members",
		"GET /api/projects/{id}/ai-chat-images/{iid}/content",
		"GET /api/projects/{id}/ai-conversations",
		"GET /api/projects/{id}/ai-conversations/{cid}",
		"GET /api/recurring-rules",
		"GET /api/roadmap-embed",
		"GET /api/roadmap-export",
		"GET /api/sprint-weekly-rules",
		"GET /api/sprints",
		"GET /api/sprints/{id}",
		"GET /api/todo-count",
		"GET /api/trash",
		"GET /api/weekly-reports/suggestions",
		"PATCH /api/board/settings",
		"PATCH /api/items/by-number/{number}/assignee",
		"PATCH /api/items/by-number/{number}/comments/{id}",
		"PATCH /api/items/by-number/{number}/status",
		"PATCH /api/items/{id}",
		"PATCH /api/items/{id}/acl",
		"PATCH /api/labels/{id}",
		"PATCH /api/projects/{id}",
		"PATCH /api/projects/{id}/ai-proposals/{pid}",
		"PATCH /api/recurring-rules/{id}",
		"PATCH /api/sprint-weekly-rules/{id}",
		"PATCH /api/sprints/{id}",
		"POST /api/code-line-records",
		"POST /api/coverage-records",
		"POST /api/item-search",
		"POST /api/items",
		"POST /api/items/by-number/{number}/ai-chat",
		"POST /api/items/by-number/{number}/attachments",
		"POST /api/items/by-number/{number}/attachments/from-ai-chat-images",
		"POST /api/items/by-number/{number}/comments",
		"POST /api/items/refined",
		"POST /api/items/{id}/restore",
		"POST /api/items/{id}/unarchive",
		"POST /api/labels",
		"POST /api/perf-records",
		"POST /api/pr-titles",
		"POST /api/projects", // anyone may create one: the caller becomes its first member
		"POST /api/projects/{id}/ai-chat",
		"POST /api/projects/{id}/members",
		"POST /api/projects/{id}/ai-chat-images",
		"POST /api/recurring-rules",
		"POST /api/sprints",
		"POST /api/sprints/{id}/activate",
		"POST /api/sprints/{id}/complete",
		"POST /api/users/me/api-keys/projects/{projectId}",
		"PUT /api/backlog/order",
		"PUT /api/header-menu",
		"PUT /api/items/by-number/{number}/command-templates",
		"PUT /api/items/order",
		"POST /api/columns",
		"PUT /api/list-filter",
		"PUT /api/projects/order",
		"PUT /api/projects/{id}/hidden",
		"GET /api/projects/{id}/tech-doc",
		"PUT /api/projects/{id}/tech-doc",
		"PUT /api/sprints/{id}/items",
	},
}

func TestEveryRouteIsClassified(t *testing.T) {
	t.Parallel()
	classified := map[string]routeAccess{}
	for access, patterns := range routeAccessTable {
		for _, p := range patterns {
			if other, dup := classified[p]; dup {
				t.Errorf("%s is both %s and %s", p, other, access)
			}
			classified[p] = access
		}
	}
	for _, line := range registeredRoutes() {
		pattern, _, _ := strings.Cut(line, "\t")
		if _, ok := classified[pattern]; !ok {
			t.Errorf("%s is not in routeAccessTable", pattern)
		}
		delete(classified, pattern)
	}
	for p := range classified {
		t.Errorf("%s is in routeAccessTable but not registered", p)
	}
}

// The middleware must let exactly the public and job routes through without a login.
func TestRoutesWithoutLoginAreClassifiedAsSuch(t *testing.T) {
	t.Parallel()
	for access, patterns := range routeAccessTable {
		for _, p := range patterns {
			method, path, _ := strings.Cut(p, " ")
			want := access == routePublic || access == routeJob
			if got := sessionExempt(httptest.NewRequest(method, path, nil)); got != want {
				t.Errorf("sessionExempt(%s) = %v, want %v for %s", p, got, want, access)
			}
		}
	}
}

func TestAdminRoutesRejectMembers(t *testing.T) {
	t.Parallel()
	m := fresh()
	h, session := NewHandler(m), memberSession(t, m)
	for _, p := range routeAccessTable[routeAdmin] {
		method, path, _ := strings.Cut(p, " ")
		path = strings.ReplaceAll(path, "{id}", "1")
		if res := requestWithCookie(h, method, path, `{}`, session); res.Code != http.StatusForbidden {
			t.Errorf("%s as a member = %d %s, want 403", p, res.Code, res.Body)
		}
	}
}
