package kanban

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestDecodeRequiresJSONContentType(t *testing.T) {
	h := NewHandler(fresh())
	post := func(ct string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/items", strings.NewReader(`{"columnId":1,"title":"t","description":"d"}`))
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		if w := post(ct); w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), msgUnsupportedContentType) {
			t.Fatalf("Content-Type %q=%d %s", ct, w.Code, w.Body)
		}
	}
	if w := post("application/json; charset=utf-8"); w.Code != 201 && w.Code != 200 {
		t.Fatalf("json with charset=%d %s", w.Code, w.Body)
	}
}

func TestBodylessDeleteNeedsNoContentType(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "x", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("DELETE", "/api/items/"+strconv.FormatInt(item.ID, 10), nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code >= 400 {
		t.Fatalf("bodyless DELETE without Content-Type=%d %s", w.Code, w.Body)
	}
}
