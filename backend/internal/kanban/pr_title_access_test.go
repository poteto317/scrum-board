package kanban

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type countPRAccessRepo struct {
	*memoryRepo
	batchN int
	getN   int
}

func (r *countPRAccessRepo) UserCanResolvePRURLs(ctx context.Context, user *User, urls []string) (map[string]bool, error) {
	r.batchN++
	return r.memoryRepo.UserCanResolvePRURLs(ctx, user, urls)
}

func (r *countPRAccessRepo) GetItem(ctx context.Context, id int64) (Item, error) {
	r.getN++
	return r.memoryRepo.GetItem(ctx, id)
}

func TestBatchPRTitlesUsesBatchedAccessWithoutGetItem(t *testing.T) {
	base := fresh()
	repo := &countPRAccessRepo{memoryRepo: base}
	rt := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"title":"T"}`)),
		}, nil
	})
	h := NewHandler(repo, WithPRTitleResolver(NewPRTitleResolver(rt)))
	_, err := repo.CreateItem(t.Context(), ItemInput{
		Title: "a", ColumnID: 1, PRURLs: []string{"https://github.com/o/r/pull/1", "https://github.com/o/r/pull/2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := `{"urls":["https://github.com/o/r/pull/1","https://github.com/o/r/pull/2","https://github.com/o/r/pull/9"]}`
	req := httptest.NewRequest(http.MethodPost, "/api/pr-titles", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	rec := httptest.NewRecorder()
	repo.batchN, repo.getN = 0, 0
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d %s", rec.Code, rec.Body)
	}
	if repo.batchN != 1 {
		t.Fatalf("UserCanResolvePRURLs called %d times; want 1", repo.batchN)
	}
	if repo.getN != 0 {
		t.Fatalf("GetItem called %d times; want 0 on batch access", repo.getN)
	}
	var out struct {
		Titles map[string]string `json:"titles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Titles["https://github.com/o/r/pull/9"] != FallbackPRTitle("https://github.com/o/r/pull/9") {
		t.Fatalf("unlinked=%q", out.Titles["https://github.com/o/r/pull/9"])
	}
}

func TestBatchPRTitlesRestrictedLinkedSkipsGitHub(t *testing.T) {
	repo := fresh()
	hash, err := HashPassword("member-pass-123")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	repo.users = append(repo.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	repo.putSession(Session{ID: "mem-session", UserID: 2, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	u := "https://github.com/o/r/pull/5"
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "secret", ColumnID: 1, PRURLs: []string{u}})
	if err != nil {
		t.Fatal(err)
	}
	card.ViewAccess = ViewAccessRestricted
	repo.cards[card.ID] = card
	repo.aclEntries[card.ID] = ItemACL{ViewUserIDs: []int64{1}} // admin only
	var trips int
	rt := roundTripFunc(func(*http.Request) (*http.Response, error) {
		trips++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"title":"Secret"}`))}, nil
	})
	h := NewHandler(repo, WithPRTitleResolver(NewPRTitleResolver(rt)))
	req := httptest.NewRequest(http.MethodPost, "/api/pr-titles", strings.NewReader(`{"urls":["`+u+`"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "mem-session"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status=%d %s", w.Code, w.Body)
	}
	var out struct {
		Titles map[string]string `json:"titles"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Titles[u] != FallbackPRTitle(u) {
		t.Fatalf("restricted linked must fallback without GitHub: got %q want %q", out.Titles[u], FallbackPRTitle(u))
	}
	if trips != 0 {
		t.Fatalf("github trips=%d want 0", trips)
	}
}

func TestUserCanResolvePRURLsAnyCanViewAmongLinkedItems(t *testing.T) {
	repo := fresh()
	hash, err := HashPassword("member-pass-123")
	if err != nil {
		t.Fatal(err)
	}
	repo.users = append(repo.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	u := "https://github.com/o/r/pull/88"
	denied, err := repo.CreateItem(t.Context(), ItemInput{Title: "no", ColumnID: 1, PRURLs: []string{u}})
	if err != nil {
		t.Fatal(err)
	}
	denied.ViewAccess = ViewAccessRestricted
	repo.cards[denied.ID] = denied
	repo.aclEntries[denied.ID] = ItemACL{ViewUserIDs: []int64{1}}
	allowed, err := repo.CreateItem(t.Context(), ItemInput{Title: "yes", ColumnID: 1, PRURLs: []string{u}})
	if err != nil {
		t.Fatal(err)
	}
	member := repo.withMemberProjects(repo.users[1])
	out, err := repo.UserCanResolvePRURLs(t.Context(), &member, []string{u})
	if err != nil {
		t.Fatal(err)
	}
	if !out[u] {
		t.Fatalf("any-CanView should allow via open item %d: %v", allowed.ID, out)
	}
}

func TestUserCanResolvePRURLsAllowsEvidenceURLOnly(t *testing.T) {
	repo := fresh()
	card, err := repo.CreateItem(t.Context(), ItemInput{Title: "h", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	url := "https://github.com/o/r/pull/77"
	repo.evidenceURLs = map[int64][]string{card.ID: {url}}
	out, err := repo.UserCanResolvePRURLs(t.Context(), &repo.users[0], []string{url})
	if err != nil {
		t.Fatal(err)
	}
	if !out[url] {
		t.Fatalf("evidence-only URL not allowed: %v", out)
	}
}
