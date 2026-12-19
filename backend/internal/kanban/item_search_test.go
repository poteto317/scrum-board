package kanban

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestItemSearchAPI(t *testing.T) {
	m, card, secret, _, session := relatedACLFixture(t)
	h := NewHandler(m)
	const path = "/api/item-search"
	if w := requestAnon(h, "POST", path, "{}"); w.Code != 401 {
		t.Fatalf("anonymous %d", w.Code)
	}
	if bumpsRevisionFor(httptest.NewRequest("POST", path, nil)) {
		t.Fatal("search bumps revision")
	}
	for _, body := range []string{
		`{"projectId":0,"query":"foo"}`,
		`{"projectId":1}`,
		`{"projectId":1,"query":"` + strings.Repeat("あ", 201) + `"}`,
		`{"projectId":1,"query":"` + strings.Repeat("a ", 21) + `"}`,
	} {
		if w := request(h, "POST", path, body); w.Code != 400 {
			t.Fatalf("%s => %d", body, w.Code)
		}
	}
	now := time.Now()
	card.Title = "OPEN%_"
	card.Description = "説明"
	card.Solution = "対応"
	card.ArchivedAt = &now
	m.cards[card.ID] = card
	if _, err := m.CreateComment(t.Context(), card.ID, "admin", "返信", 1); err != nil {
		t.Fatal(err)
	}
	secret.Title = "秘密"
	m.cards[secret.ID] = secret
	for _, projectID := range []int64{1, 2} {
		excluded, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "範囲外"})
		if err != nil {
			t.Fatal(err)
		}
		excluded.ProjectID = projectID
		if projectID == 1 {
			excluded.DeletedAt = &now
		}
		m.cards[excluded.ID] = excluded
	}
	search := func(q string, n int, more bool) {
		t.Helper()
		w := requestWithCookie(h, "POST", path, fmt.Sprintf(`{"projectId":1,"query":%q}`, q), session.ID)
		var got struct {
			Items []struct {
				ProjectID, Number int64
				Title             string
				Archived          bool
			}
			HasMore bool
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Items == nil || len(got.Items) != n || got.HasMore != more {
			t.Fatalf("%q => %d %s", q, w.Code, w.Body)
		}
		for _, it := range got.Items {
			if it.ProjectID != 1 || it.Number == 0 || it.Title == "" || it.Archived != (it.Title == card.Title) {
				t.Fatalf("%+v", it)
			}
		}
	}
	search("open%_　説明 対応 返信", 1, false)
	for _, q := range []string{"　 ", "秘密", "範囲外", "open missing", fmt.Sprint(card.Number), "#" + fmt.Sprint(card.Number), "allowed%", "allowed_"} {
		search(q, 0, false)
	}
	for i := range 21 {
		if _, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "hit123"}); err != nil {
			t.Fatal(err)
		}
		if i == 19 {
			search("123", 20, false)
		}
	}
	search("123", 20, true)
}
