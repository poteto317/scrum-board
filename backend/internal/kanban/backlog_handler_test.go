package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestReorderBacklogHandler(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	for _, title := range []string{"A", "B", "C"} {
		w := request(h, "POST", "/api/items", `{"title":"`+title+`","columnId":1}`)
		if w.Code != 201 {
			t.Fatalf("create %s: %d %s", title, w.Code, w.Body)
		}
	}

	w := request(h, "PUT", "/api/backlog/order", `{"itemIds":[3,1,2]}`)
	if w.Code != 200 {
		t.Fatalf("reorder: %d %s", w.Code, w.Body)
	}
	var resp struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	want := []int64{3, 1, 2}
	if len(resp.Items) != len(want) {
		t.Fatalf("len=%d want %d", len(resp.Items), len(want))
	}
	for i, c := range resp.Items {
		if c.ID != want[i] || c.BacklogPosition != i {
			t.Fatalf("card[%d]=%+v want id=%d pos=%d", i, c, want[i], i)
		}
	}

	w = request(h, "GET", "/api/backlog", "")
	if w.Code != 200 {
		t.Fatalf("get backlog: %d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	for i, c := range resp.Items {
		if c.ID != want[i] {
			t.Fatalf("GET backlog[%d].ID=%d want %d", i, c.ID, want[i])
		}
	}

	w = request(h, "POST", "/api/items", `{"title":"D","columnId":2}`)
	if w.Code != 201 {
		t.Fatalf("create after reorder: %d %s", w.Code, w.Body)
	}
	var created Item
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.BacklogPosition != 3 {
		t.Fatalf("new card backlogPosition=%d want 3", created.BacklogPosition)
	}
	w = request(h, "GET", "/api/backlog", "")
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 4 || resp.Items[3].ID != created.ID {
		t.Fatalf("expected D at end, got %+v", resp.Items)
	}
}

func TestReorderBacklogValidationAndConflict(t *testing.T) {
	seed := func() *memoryRepo {
		r := fresh()
		r.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "A", BacklogPosition: 0}
		r.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "B", BacklogPosition: 1}
		r.cards[3] = Item{ID: 3, ProjectID: 1, Number: 3, ColumnID: 3, Title: "C", BacklogPosition: 2}
		r.next = 4
		return r
	}
	cases := []struct {
		name, body string
		status     int
	}{
		{"missing field", `{}`, 400},
		{"null itemIds", `{"itemIds":null}`, 400},
		{"empty array", `{"itemIds":[]}`, 400},
		{"zero id", `{"itemIds":[1,0,3]}`, 400},
		{"negative id", `{"itemIds":[1,-2,3]}`, 400},
		{"duplicate id", `{"itemIds":[1,2,2]}`, 400},
		{"unknown field", `{"itemIds":[1,2,3],"extra":true}`, 400},
		{"malformed json", `{`, 400},
		{"multiple json", `{"itemIds":[1,2,3]}{}`, 400},
		{"missing existing card", `{"itemIds":[1,2]}`, 409},
		{"unknown card id", `{"itemIds":[1,2,99]}`, 409},
		{"extra card id", `{"itemIds":[1,2,3,99]}`, 409},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := seed()
			h := NewHandler(r)
			w := request(h, "PUT", "/api/backlog/order", tc.body)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", w.Code, tc.status, w.Body)
			}
			cards, _ := r.Backlog(context.Background())
			if len(cards) != 3 || cards[0].ID != 1 || cards[1].ID != 2 || cards[2].ID != 3 {
				t.Fatalf("backlog mutated on error: %+v", cards)
			}
		})
	}
}

type backlogOrderFailureRepo struct {
	*memoryRepo
	err error
}

func (r backlogOrderFailureRepo) ReorderBacklog(context.Context, []int64) ([]Item, error) {
	return nil, r.err
}

func TestReorderBacklogStorageFailure(t *testing.T) {
	internalSecret := "internal-mysql-connection-lost-secret"
	mem := fresh()
	mem.cards[1] = Item{ID: 1, ProjectID: 1, Number: 1, ColumnID: 1, Title: "A", BacklogPosition: 0}
	mem.cards[2] = Item{ID: 2, ProjectID: 1, Number: 2, ColumnID: 1, Title: "B", BacklogPosition: 1}
	r := backlogOrderFailureRepo{memoryRepo: mem, err: errors.New(internalSecret)}
	w := request(NewHandler(r), "PUT", "/api/backlog/order", `{"itemIds":[2,1]}`)
	if w.Code != 500 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), internalSecret) {
		t.Fatalf("leaked internal error detail: %s", w.Body.String())
	}
	cards, _ := mem.Backlog(context.Background())
	if len(cards) != 2 || cards[0].ID != 1 || cards[1].ID != 2 {
		t.Fatalf("backlog mutated on storage failure: %+v", cards)
	}
}

func seedBacklogCards(n int) *memoryRepo {
	r := fresh()
	for i := 1; i <= n; i++ {
		r.cards[int64(i)] = Item{ID: int64(i), ProjectID: 1, Number: int64(i), ColumnID: 1, Title: string(rune('A' + i - 1)), BacklogPosition: i - 1}
	}
	r.next = int64(n + 1)
	return r
}

func reorderBacklogIDs(t *testing.T, h http.Handler, body string) []Item {
	t.Helper()
	w := request(h, "PUT", "/api/backlog/order", body)
	if w.Code != 200 {
		t.Fatalf("reorder %s: %d %s", body, w.Code, w.Body)
	}
	var resp struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Items == nil {
		t.Fatalf("items must be [] (not null) when nothing changed: %s", w.Body)
	}
	return resp.Items
}

// The response carries only the cards whose position changed, ascending by new position (card #316).
func TestReorderBacklogRespondsWithChangedCardsOnly(t *testing.T) {
	h := NewHandler(seedBacklogCards(4))
	got := reorderBacklogIDs(t, h, `{"itemIds":[2,1,3,4]}`)
	if len(got) != 2 || got[0].ID != 2 || got[0].BacklogPosition != 0 || got[1].ID != 1 || got[1].BacklogPosition != 1 {
		t.Fatalf("want only cards 2,1 at positions 0,1; got %+v", got)
	}
	if got := reorderBacklogIDs(t, h, `{"itemIds":[2,1,3,4]}`); len(got) != 0 {
		t.Fatalf("re-sending the current order changes nothing; got %+v", got)
	}
	w := request(h, "PUT", "/api/backlog/order", `{"itemIds":[2,1,3,4]}`)
	if !strings.Contains(w.Body.String(), `"items":[]`) {
		t.Fatalf("empty change must serialize as []: %s", w.Body)
	}
}

// The handler decides from one light BacklogOrder read: no full Backlog read, no per-id GetItem, and allowlist
// entries are loaded only when some card is restricted.
func TestReorderBacklogHandlerReadsAreLight(t *testing.T) {
	r := seedBacklogCards(4)
	h := NewHandler(r)
	reorderBacklogIDs(t, h, `{"itemIds":[4,3,2,1]}`)
	if n := r.backlogCalls.Load(); n != 0 {
		t.Fatalf("Backlog calls=%d want 0", n)
	}
	if n := r.getItemCalls.Load(); n != 0 {
		t.Fatalf("GetItem calls=%d want 0", n)
	}
	if n := r.backlogOrderCalls.Load(); n != 1 {
		t.Fatalf("BacklogOrder calls=%d want 1", n)
	}
	if n := r.aclListCalls.Load(); n != 0 {
		t.Fatalf("ListACLEntriesForItems calls=%d want 0 when no card is restricted", n)
	}

	r2 := seedBacklogCards(3)
	c := r2.cards[2]
	c.EditAccess = EditAccessRestricted
	r2.cards[2] = c
	reorderBacklogIDs(t, NewHandler(r2), `{"itemIds":[3,2,1]}`)
	if n := r2.aclListCalls.Load(); n != 1 {
		t.Fatalf("ListACLEntriesForItems calls=%d want 1 when a card is restricted", n)
	}
}

func memberSession(t *testing.T, m *memoryRepo) string {
	t.Helper()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	sess := Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	return sess.ID
}

// A card the user cannot see keeps its slot and never appears in the response, even when its stored position changes.
func TestReorderBacklogResponseOmitsHiddenCards(t *testing.T) {
	m := seedBacklogCards(3)
	secret := m.cards[2]
	secret.ViewAccess = ViewAccessRestricted
	secret.EditAccess = EditAccessRestricted
	secret.BacklogPosition = 5 // not contiguous: the reorder moves it to its slot
	m.cards[2] = secret
	m.aclEntries[2] = ItemACL{ViewUserIDs: []int64{1}, EditUserIDs: []int64{1}}
	sid := memberSession(t, m)
	h := NewHandler(m)
	w := requestWithCookie(h, "PUT", "/api/backlog/order", `{"itemIds":[3,1]}`, sid)
	if w.Code != 200 {
		t.Fatalf("reorder: %d %s", w.Code, w.Body)
	}
	var resp struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if m.cards[2].BacklogPosition == 5 {
		t.Fatal("test setup: the hidden card's stored position should have changed")
	}
	if len(resp.Items) == 0 {
		t.Fatal("visible cards moved; expected them in the response")
	}
	for _, it := range resp.Items {
		if it.ID == 2 {
			t.Fatalf("hidden card leaked into the response: %+v", resp.Items)
		}
	}
}

// Editing a submitted card without edit rights is 403 and writes nothing.
func TestReorderBacklogRequiresEditOnSubmittedCards(t *testing.T) {
	m := seedBacklogCards(3)
	locked := m.cards[1]
	locked.EditAccess = EditAccessRestricted
	m.cards[1] = locked
	m.aclEntries[1] = ItemACL{EditUserIDs: []int64{1}}
	sid := memberSession(t, m)
	w := requestWithCookie(NewHandler(m), "PUT", "/api/backlog/order", `{"itemIds":[3,2,1]}`, sid)
	if w.Code != 403 {
		t.Fatalf("status=%d want 403: %s", w.Code, w.Body)
	}
	if m.cards[3].BacklogPosition != 2 {
		t.Fatalf("a rejected reorder must not write: %+v", m.cards[3])
	}
}
