package kanban

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func decodeJSONMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("invalid JSON: %v body=%s", err, body)
	}
	return raw
}

func TestBoardMetaReturnsColumnsAndSettingsWithoutItems(t *testing.T) {
	repo := fresh()
	repo.settings.CardLayout = CardLayoutFree
	if _, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "x", Description: ""}); err != nil {
		t.Fatal(err)
	}
	w := request(NewHandler(repo), "GET", "/api/board/meta", "")
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	raw := decodeJSONMap(t, w.Body.Bytes())
	if len(raw) != 2 {
		t.Fatalf("want only columns and settings, got keys %v", raw)
	}
	if _, ok := raw["items"]; ok {
		t.Fatalf("items must not be returned: %s", w.Body)
	}
	cols, ok := raw["columns"].([]any)
	if !ok || len(cols) != 3 {
		t.Fatalf("columns=%v", raw["columns"])
	}
	settings, ok := raw["settings"].(map[string]any)
	if !ok {
		t.Fatalf("missing settings: %s", w.Body)
	}
	if settings["cardLayout"] != CardLayoutFree {
		t.Fatalf("cardLayout=%v", settings["cardLayout"])
	}
	if settings["mobileBoardColumnId"] != float64(1) || settings["activeProjectId"] != float64(1) {
		t.Fatalf("settings=%v", settings)
	}
}

func TestBoardMetaMatchesBoardEnvelope(t *testing.T) {
	repo := fresh()
	repo.settings.ActiveProjectID = 999 // missing project: resolved like GET /api/board
	repo.settings.MobileBoardColumnID = 999
	repo.columns = append(repo.columns, Column{ID: 4, Name: "Review", Position: 3})
	h := NewHandler(repo)
	meta := request(h, "GET", "/api/board/meta", "")
	board := request(h, "GET", "/api/board", "")
	if meta.Code != 200 || board.Code != 200 {
		t.Fatalf("meta=%d board=%d", meta.Code, board.Code)
	}
	var m BoardMeta
	var b Board
	if err := json.Unmarshal(meta.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(board.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Columns, b.Columns) {
		t.Fatalf("columns differ: meta=%v board=%v", m.Columns, b.Columns)
	}
	if !reflect.DeepEqual(m.Settings, b.Settings) {
		t.Fatalf("settings differ: meta=%+v board=%+v", m.Settings, b.Settings)
	}
}

func TestBoardMetaETag304(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	first := request(h, "GET", "/api/board/meta", "")
	etag := first.Header().Get("ETag")
	if first.Code != 200 || etag == "" {
		t.Fatalf("status=%d etag=%q", first.Code, etag)
	}
	again := requestWithETag(h, "GET", "/api/board/meta", etag)
	if again.Code != 304 || again.Body.Len() != 0 {
		t.Fatalf("status=%d body=%q", again.Code, again.Body)
	}
	repo.columns = append(repo.columns, Column{ID: 4, Name: "Review", Position: 3})
	// A write through the API moves the board revision (withRevisionBump); this test edits the
	// repository directly, so it moves the revision itself.
	if err := repo.BumpBoardRevision(t.Context()); err != nil {
		t.Fatal(err)
	}
	changed := requestWithETag(h, "GET", "/api/board/meta", etag)
	if changed.Code != 200 || changed.Header().Get("ETag") == etag {
		t.Fatalf("status=%d etag=%q old=%q", changed.Code, changed.Header().Get("ETag"), etag)
	}
}

func TestBoardMetaRequiresSession(t *testing.T) {
	w := requestAnon(NewHandler(fresh()), "GET", "/api/board/meta", "")
	if w.Code != 401 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
}

func TestBoardMetaAllowsNonAdminUser(t *testing.T) {
	const secretTitle = "restricted-secret-title-118"
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	secret, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: secretTitle, Description: "d"})
	secret.ViewAccess = ViewAccessRestricted
	secret.EditAccess = EditAccessRestricted
	m.cards[secret.ID] = secret
	m.aclEntries = map[int64]ItemACL{secret.ID: {ViewUserIDs: []int64{1}}}
	sess := Session{ID: "mem-meta-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	h := NewHandler(m)

	member := requestWithCookie(h, "GET", "/api/board/meta", "", sess.ID)
	admin := request(h, "GET", "/api/board/meta", "")
	if member.Code != 200 {
		t.Fatalf("status=%d body=%s", member.Code, member.Body)
	}
	if member.Body.String() != admin.Body.String() {
		t.Fatalf("member and admin differ:\nmember=%s\nadmin=%s", member.Body, admin.Body)
	}
	if strings.Contains(member.Body.String(), secretTitle) {
		t.Fatalf("leaked restricted item: %s", member.Body)
	}
}

// scopedColumnsRepo has project 2 next to the active project 1, one column for each and three for both.
func scopedColumnsRepo() *memoryRepo {
	m := fresh()
	m.projects = append(m.projects, Project{ID: 2, Name: "two", Position: 1})
	m.columns = append(m.columns,
		Column{ID: 4, Name: "OnlyOne", Position: 4, ProjectID: 1},
		Column{ID: 5, Name: "OnlyTwo", Position: 5, ProjectID: 2})
	return m
}

func boardMetaOf(t *testing.T, h http.Handler, query string) BoardMeta {
	t.Helper()
	w := request(h, "GET", "/api/board/meta"+query, "")
	var meta BoardMeta
	if err := json.Unmarshal(w.Body.Bytes(), &meta); w.Code != 200 || err != nil {
		t.Fatalf("%s = %d %s (%v)", query, w.Code, w.Body, err)
	}
	return meta
}

func columnIDs(cols []Column) []int64 {
	ids := []int64{}
	for _, c := range cols {
		ids = append(ids, c.ID)
	}
	return ids
}

func TestBoardMetaForProject(t *testing.T) {
	m := scopedColumnsRepo()
	m.settings.MobileBoardColumnID = 4
	h := NewHandler(m)
	two := boardMetaOf(t, h, "?projectId=2")
	if got := columnIDs(two.Columns); !slices.Equal(got, []int64{1, 2, 3, 5}) {
		t.Errorf("columns = %v", got)
	}
	if two.Settings.ActiveProjectID != 1 {
		t.Errorf("active project = %d, want the stored one", two.Settings.ActiveProjectID)
	}
	if two.Settings.MobileBoardColumnID != 1 {
		t.Errorf("mobile column = %d, want one of the project", two.Settings.MobileBoardColumnID)
	}
	active := boardMetaOf(t, h, "")
	if got := columnIDs(active.Columns); !slices.Equal(got, []int64{1, 2, 3, 4}) || active.Settings.MobileBoardColumnID != 4 {
		t.Errorf("without projectId = %v, mobile column %d", got, active.Settings.MobileBoardColumnID)
	}
}

func TestBoardMetaForProjectAfterAColumnIsAdded(t *testing.T) {
	h := NewHandler(scopedColumnsRepo())
	const path = "/api/board/meta?projectId=2"
	etag := request(h, "GET", path, "").Header().Get("ETag")
	if w := requestWithETag(h, "GET", path, etag); w.Code != 304 {
		t.Fatalf("unchanged = %d", w.Code)
	}
	// The same name as a column of project 1 is free here.
	if w := request(h, "POST", "/api/columns?projectId=2", `{"name":"OnlyOne"}`); w.Code != 201 {
		t.Fatalf("add a column = %d %s", w.Code, w.Body)
	}
	if w := requestWithETag(h, "GET", path, etag); w.Code != 200 || !strings.Contains(w.Body.String(), "OnlyOne") {
		t.Errorf("= %d %s, want an answer with the column", w.Code, w.Body)
	}
	if n := strings.Count(request(h, "GET", "/api/board/meta?projectId=1", "").Body.String(), "OnlyOne"); n != 1 {
		t.Errorf("project 1 has %d columns of that name, want its own only", n)
	}
}

// A wrong projectId is refused before anything is written, and leaving it out means the active project.
func TestColumnAndSettingsRoutesCheckProjectID(t *testing.T) {
	routes := []struct{ method, path, body string }{
		{"GET", "/api/board/meta", ""},
		{"POST", "/api/columns", `{"name":"New"}`},
		{"PATCH", "/api/board/settings", `{"cardLayout":"free"}`},
	}
	for _, rt := range routes {
		t.Run(rt.method+" "+rt.path, func(t *testing.T) {
			m := scopedColumnsRepo()
			h := NewHandler(m)
			before := outsiderState(m)
			settings := m.settings
			for _, q := range []string{"?projectId=999", "?projectId=0", "?projectId=-1", "?projectId=x", "?projectId=", "?projectId=1&projectId=2"} {
				w := request(h, rt.method, rt.path+q, rt.body)
				if want := request(h, "GET", "/api/board"+q, ""); w.Code != 400 || w.Body.String() != want.Body.String() {
					t.Errorf("%s = %d %s, want 400 %s", q, w.Code, w.Body, want.Body)
				}
			}
			if !reflect.DeepEqual(outsiderState(m), before) || m.settings != settings {
				t.Error("a refused request changed something")
			}
			scoped, plain := request(NewHandler(scopedColumnsRepo()), rt.method, rt.path+"?projectId=1", rt.body), request(NewHandler(scopedColumnsRepo()), rt.method, rt.path, rt.body)
			if scoped.Code >= 300 || scoped.Code != plain.Code {
				t.Errorf("projectId=1 = %d %s, want %d", scoped.Code, scoped.Body, plain.Code)
			}
			if rt.method != "GET" && scoped.Body.String() != plain.Body.String() {
				t.Errorf("projectId=1 answers %s, want %s", scoped.Body, plain.Body)
			}
		})
	}
}

// The outsider names a project of others in the query, and something harmless in the body.
func TestOutsiderCannotNameAProjectForSharedSettings(t *testing.T) {
	m, h, outsider := outsiderFixture(t, 2)
	send := func(query string) *httptest.ResponseRecorder {
		return requestWithCookie(h, "PATCH", "/api/board/settings"+query, `{"cardLayout":"free"}`, outsider)
	}
	others, missing := send("?projectId=2"), send("?projectId=9999")
	if others.Code != 400 || others.Body.String() != missing.Body.String() {
		t.Errorf("= %d %s, want the answer for a missing project: %d %s", others.Code, others.Body, missing.Code, missing.Body)
	}
	if m.settings.CardLayout != CardLayoutPack {
		t.Error("the refused request changed the layout")
	}
}

func TestBoardMetaStorageFailure(t *testing.T) {
	repo := fresh()
	repo.boardMetaFail = errors.New("db exploded: secret-dsn")
	w := request(NewHandler(repo), "GET", "/api/board/meta", "")
	if w.Code != 500 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "secret-dsn") {
		t.Fatalf("leaked internal error: %s", w.Body)
	}
}
