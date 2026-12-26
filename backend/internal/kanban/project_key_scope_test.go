package kanban

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestProjectKeyScopeHTTP(t *testing.T) {
	repo := fresh()
	repo.projects = append(repo.projects, Project{ID: 2, Name: "Second"})
	_, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "outside-scope"})
	if err != nil {
		t.Fatal(err)
	}
	created, err := repo.CreateProjectAPIKey(t.Context(), 1, 2, "automation")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(repo, WithBlobStorage(NewMemoryBlobStorage()))
	key := created.APIKey
	check := func(method, path, body string, status int) string {
		t.Helper()
		w := requestWithAPIKey(h, method, path, body, key)
		if w.Code != status || strings.Contains(w.Body.String(), "outside-scope") {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	var card Item
	if err := json.Unmarshal([]byte(check("POST", "/api/items", `{"columnId":1,"title":"inside"}`, 201)), &card); err != nil || card.ProjectID != 2 || card.Number != 1 || card.ID != 2 {
		t.Fatalf("auto project: %+v %v", card, err)
	}
	for _, path := range []string{"/api/board", "/api/board?projectId=2", "/api/items/by-number/1", "/api/items/2"} {
		if !strings.Contains(check("GET", path, "", 200), "inside") {
			t.Fatal(path)
		}
	}
	// The settings name the project of the key, not the one its owner is looking at.
	if board := check("GET", "/api/board", "", 200); !strings.Contains(board, `"activeProjectId":2`) || strings.Contains(board, `"projectIds":[1]`) {
		t.Fatalf("board of the key: %s", board)
	}
	check("GET", "/api/backlog", "", 200)
	upload := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Cookie")
		r.Header.Set("X-Api-Key", key)
		h.ServeHTTP(w, r)
	})
	response := postPNG(t, upload, 1, "description", "scope.png", pngBytes(), nil)
	var att Attachment
	if response.Code != 201 || json.Unmarshal(response.Body.Bytes(), &att) != nil || att.ItemID != card.ID {
		t.Fatalf("attachment: %d %s", response.Code, response.Body)
	}
	contentPath := "/api/items/by-number/1/attachments/" + strconv.FormatInt(att.ID, 10)
	check("GET", contentPath+"/content", "", 200)
	check("GET", contentPath+"/content?projectId=1", "", 403)
	check("DELETE", contentPath, "", 204)
	check("GET", "/api/items/by-number/1/attachments", "", 200)
	check("GET", "/api/items/by-number/1/comments", "", 200)
	check("PATCH", "/api/items/by-number/1/assignee", `{"assignee":"cursor"}`, 200)
	if repo.cards[2].Assignee != "Cursor" || repo.cards[1].Assignee != "" {
		t.Fatal("wrong assignee target")
	}
	const comments = "/api/items/by-number/1/comments"
	var comment Comment
	if err := json.Unmarshal([]byte(check("POST", comments, `{"body":"hello"}`, 201)), &comment); err != nil || comment.ItemID != 2 {
		t.Fatal("wrong comment target")
	}
	path := comments + "/" + strconv.FormatInt(comment.ID, 10)
	check("PATCH", path, `{"body":"updated"}`, 200)
	check("DELETE", path+"?projectId=1", "", 403)
	check("DELETE", path, "", 204)
	check("PATCH", "/api/items/by-number/1/status", `{"status":"Doing","assignee":"Claude"}`, 200)
	if repo.cards[1].ColumnID != 1 || repo.cards[2].ColumnID != 2 {
		t.Fatal("status updated wrong project")
	}
	check("PATCH", "/api/items/2", `{"title":"changed"}`, 200)
	for _, path := range []string{"/api/users", "/api/projects", "/api/users/me/api-keys", "/api/board?projectId=1", "/api/items/by-number/1/attachments?projectId=1", "/api/items/1?projectId=2"} {
		check("GET", path, "", 403)
	}
	check("PUT", "/api/projects/2/hidden", `{"hidden":true}`, 403)
	check("GET", "/api/board?projectId=2&projectId=1", "", 400)
	check("GET", "/api/board?projectId=%ff", "", 400)
	check("POST", "/api/items", `{"title":"wrong","columnId":1,"projectId":1}`, 403)
	check("PATCH", "/api/items/2", `{"projectId":1}`, 403)
	check("PATCH", "/api/items/1", `{"title":"wrong"}`, 403)
	check("DELETE", "/api/items/1", "", 403)
	check("POST", "/api/users/me/api-keys", `{"name":"wrong"}`, 403)
	r := httptest.NewRequest("GET", "/api/projects", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cookie widened scope: %d", w.Code)
	}
	if w := requestWithBearer(h, "GET", "/api/items/by-number/1", "", key); w.Code != 200 || !strings.Contains(w.Body.String(), "changed") {
		t.Fatal(w.Code)
	}
	inside := repo.cards[2]
	inside.RelatedItems = []RelatedItem{{Kind: relatedKindItem, ProjectID: 1, Number: 1, Title: "outside-scope"}}
	repo.cards[2] = inside
	check("GET", "/api/items/2", "", 200)
	check("GET", "/api/board", "", 200)
	check("PATCH", "/api/items/2", `{"relatedItems":[]}`, 403)
	if len(repo.cards[2].RelatedItems) != 1 {
		t.Fatal("hidden relation lost")
	}
	check("POST", "/api/sessions/purge", "", 403)
	check("DELETE", "/api/items/2", "", 204)
	repo.users[0].Disabled = true
	check("GET", "/api/board", "", 401)
	repo.users[0].Disabled = false
	if err := repo.RevokeAPIKey(t.Context(), 1, created.ID); err != nil {
		t.Fatal(err)
	}
	check("GET", "/api/board", "", 401)
}
