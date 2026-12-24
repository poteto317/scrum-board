package kanban

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRelatedPeerAddForbidden(t *testing.T) {
	m, open, secret, _, sess := relatedACLFixture(t)
	h := NewHandler(m)
	beforeHist, _ := m.History(t.Context(), open.Number, 1, 0)
	beforePeer := m.cards[secret.ID]

	body := `{"relatedItems":[{"kind":"item","number":` + strconv.FormatInt(secret.Number, 10) + `,"projectId":1}]}`
	w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), body, sess.ID)
	if w.Code != 403 || !strings.Contains(w.Body.String(), msgEditForbidden) {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	gotOpen, _ := m.GetItem(t.Context(), open.ID)
	for _, rel := range gotOpen.RelatedItems {
		if rel.Number == secret.Number {
			t.Fatal("owner related updated on 403")
		}
	}
	gotPeer, _ := m.GetItem(t.Context(), secret.ID)
	for _, rel := range gotPeer.RelatedItems {
		if rel.Number == open.Number {
			t.Fatal("reverse link created on 403")
		}
	}
	afterHist, _ := m.History(t.Context(), open.Number, 1, 0)
	if len(afterHist.Events) != len(beforeHist.Events) {
		t.Fatalf("history changed: before=%d after=%d", len(beforeHist.Events), len(afterHist.Events))
	}
	if gotPeer.UpdatedAt != beforePeer.UpdatedAt {
		t.Fatalf("peer updated_at changed: %v -> %v", beforePeer.UpdatedAt, gotPeer.UpdatedAt)
	}
}

func TestRelatedPeerCreateForbidden(t *testing.T) {
	m, _, secret, _, sess := relatedACLFixture(t)
	h := NewHandler(m)
	before, _ := m.Board(t.Context())
	body := `{"title":"new","description":"d","columnId":1,"relatedItems":[{"kind":"item","number":` +
		strconv.FormatInt(secret.Number, 10) + `,"projectId":1}]}`
	w := requestWithCookie(h, "POST", "/api/items", body, sess.ID)
	if w.Code != 403 || !strings.Contains(w.Body.String(), msgEditForbidden) {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	after, _ := m.Board(t.Context())
	if len(after.Items) != len(before.Items) {
		t.Fatalf("item created on 403: before=%d after=%d", len(before.Items), len(after.Items))
	}
}

// The caller never saw the hidden peer, so a list without it does not ask to remove it.
func TestRelatedPeerHiddenIsKept(t *testing.T) {
	m, open, secret, allowed, sess := relatedACLFixture(t)
	hidden := RelatedItem{Kind: relatedKindItem, Number: secret.Number, ProjectID: 1, Title: secret.Title}
	peer := RelatedItem{Kind: relatedKindItem, Number: allowed.Number, ProjectID: 1, Title: allowed.Title}
	link := RelatedItem{Kind: relatedKindURL, URL: "https://example.com"}
	open.RelatedItems = []RelatedItem{hidden, peer}
	m.cards[open.ID] = open
	h := NewHandler(m)
	for _, tc := range []struct {
		body string
		want []RelatedItem
	}{
		{`[{"kind":"url","url":"https://example.com"}]`, []RelatedItem{hidden, link}},
		{`[]`, []RelatedItem{hidden}},
	} {
		w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), `{"relatedItems":`+tc.body+`}`, sess.ID)
		if w.Code != 200 || strings.Contains(w.Body.String(), secretPeerTitle) {
			t.Fatalf("PATCH %s: %d %s", tc.body, w.Code, w.Body)
		}
		got, _ := m.GetItem(t.Context(), open.ID)
		if !slices.EqualFunc(got.RelatedItems, tc.want, func(a, b RelatedItem) bool {
			return a.Kind == b.Kind && a.Number == b.Number && a.URL == b.URL
		}) {
			t.Errorf("after %s: related = %+v, want %+v", tc.body, got.RelatedItems, tc.want)
		}
	}
}

// A peer that went to the trash after the caller read the item must not make the save fail, but it
// cannot be added.
func TestRelatedPeerInTheTrash(t *testing.T) {
	m, open, _, allowed, sess := relatedACLFixture(t)
	h := NewHandler(m)
	now := time.Now().UTC()
	allowed.DeletedAt = &now
	m.cards[allowed.ID] = allowed
	body := fmt.Sprintf(`{"relatedItems":[{"kind":"item","number":%d,"projectId":1}]}`, allowed.Number)
	patch := func() int {
		return requestWithCookie(h, "PATCH", fmt.Sprintf("/api/items/%d", open.ID), body, sess.ID).Code
	}
	if code := patch(); code != 400 {
		t.Errorf("adding a trashed peer = %d, want 400", code)
	}
	open.RelatedItems = []RelatedItem{{Kind: relatedKindItem, Number: allowed.Number, ProjectID: 1, Title: allowed.Title}}
	m.cards[open.ID] = open
	if code := patch(); code != 200 {
		t.Errorf("saving with a peer that was trashed meanwhile = %d, want 200", code)
	}
	if got := m.cards[open.ID].RelatedItems; len(got) != 1 || got[0].Number != allowed.Number {
		t.Errorf("related = %+v, want the trashed peer to stay", got)
	}
}

func TestWithHiddenRelatedItems(t *testing.T) {
	item := func(n int64) RelatedItem { return RelatedItem{Kind: relatedKindItem, Number: n, ProjectID: 1} }
	numbers := func(items []RelatedItem) (out []int64) {
		for _, it := range items {
			out = append(out, it.Number)
		}
		return out
	}
	for name, tc := range map[string]struct{ before, shown, sent, want []RelatedItem }{
		"keeps the place":    {[]RelatedItem{item(1), item(2), item(3)}, []RelatedItem{item(1), item(3)}, []RelatedItem{item(3), item(1)}, []RelatedItem{item(3), item(2), item(1)}},
		"list got shorter":   {[]RelatedItem{item(1), item(2), item(3)}, []RelatedItem{item(1), item(2)}, nil, []RelatedItem{item(3)}},
		"sent by guessing":   {[]RelatedItem{item(1)}, nil, []RelatedItem{item(1)}, []RelatedItem{item(1)}},
		"nothing was hidden": {[]RelatedItem{item(1)}, []RelatedItem{item(1)}, nil, nil},
	} {
		if got := withHiddenRelatedItems(tc.before, tc.shown, tc.sent); !slices.Equal(numbers(got), numbers(tc.want)) {
			t.Errorf("%s: %v, want %v", name, numbers(got), numbers(tc.want))
		}
	}
}

// A peer in a project the caller may not use must look like one that does not exist.
func TestRelatedPeerInAnotherProjectLooksUnknown(t *testing.T) {
	m, h, outsider := outsiderFixture(t, 2)
	own, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "own"})
	if err != nil {
		t.Fatal(err)
	}
	const related = `"relatedItems":[{"kind":"item","number":%d,"projectId":%d}]`
	send := func(method, path, prefix string, number, project int64) string {
		w := requestWithCookie(h, method, path, `{`+prefix+fmt.Sprintf(related, number, project)+`}`, outsider)
		return fmt.Sprint(w.Code, w.Body)
	}
	for _, r := range []struct{ method, path, prefix string }{
		{"POST", "/api/items", `"title":"n","columnId":1,`},
		{"PATCH", fmt.Sprintf("/api/items/%d", own.ID), ""},
	} {
		unknown := send(r.method, r.path, r.prefix, 9999, 1)
		if !strings.HasPrefix(unknown, "400 ") {
			t.Fatalf("%s with an unknown peer = %s, want 400", r.method, unknown)
		}
		if got := send(r.method, r.path, r.prefix, outsiderItem, 2); got != unknown {
			t.Errorf("%s with a peer in another project = %s, want %s", r.method, got, unknown)
		}
	}
	// The same when the peer is already stored: the answer must not confirm a guessed number.
	stored := own
	stored.RelatedItems = []RelatedItem{{Kind: relatedKindItem, Number: outsiderItem, ProjectID: 2, Title: outsiderSecret}}
	m.cards[own.ID] = stored
	path := fmt.Sprintf("/api/items/%d", own.ID)
	if got, unknown := send("PATCH", path, "", outsiderItem, 2), send("PATCH", path, "", 9999, 2); got != unknown || !strings.HasPrefix(got, "400 ") {
		t.Errorf("PATCH with a stored peer in another project = %s, want %s", got, unknown)
	}
	m.cards[own.ID] = own
	if w := requestWithCookie(h, "PATCH", fmt.Sprintf("/api/items/%d", own.ID), `{"projectId":2}`, outsider); w.Code != 400 || m.cards[own.ID].ProjectID != 1 {
		t.Errorf("moving into another project = %d %s, project %d; want 400 and 1", w.Code, w.Body, m.cards[own.ID].ProjectID)
	}
}

func TestRelatedPeerPartialReject(t *testing.T) {
	m, open, secret, allowed, sess := relatedACLFixture(t)
	h := NewHandler(m)
	body := `{"relatedItems":[` +
		`{"kind":"item","number":` + strconv.FormatInt(allowed.Number, 10) + `,"projectId":1},` +
		`{"kind":"item","number":` + strconv.FormatInt(secret.Number, 10) + `,"projectId":1}` +
		`]}`
	w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), body, sess.ID)
	if w.Code != 403 {
		t.Fatalf("partial update: %d %s", w.Code, w.Body)
	}
	gotAllowed, _ := m.GetItem(t.Context(), allowed.ID)
	for _, rel := range gotAllowed.RelatedItems {
		if rel.Number == open.Number {
			t.Fatal("allowed peer got reverse link on partial reject")
		}
	}
	createBody := `{"title":"partial","description":"d","columnId":1,"relatedItems":[` +
		`{"kind":"item","number":` + strconv.FormatInt(allowed.Number, 10) + `,"projectId":1},` +
		`{"kind":"item","number":` + strconv.FormatInt(secret.Number, 10) + `,"projectId":1}` +
		`]}`
	before, _ := m.Board(t.Context())
	w = requestWithCookie(h, "POST", "/api/items", createBody, sess.ID)
	if w.Code != 403 {
		t.Fatalf("partial create: %d %s", w.Code, w.Body)
	}
	after, _ := m.Board(t.Context())
	if len(after.Items) != len(before.Items) {
		t.Fatal("create succeeded on partial reject")
	}
}

func TestRelatedPeerAddAllowed(t *testing.T) {
	m, open, _, allowed, _ := relatedACLFixture(t)
	h := NewHandler(m)
	body := `{"relatedItems":[{"kind":"item","number":` + strconv.FormatInt(allowed.Number, 10) + `,"projectId":1}]}`
	w := request(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), body)
	if w.Code != 200 {
		t.Fatalf("admin add: %d %s", w.Code, w.Body)
	}
	got, _ := m.GetItem(t.Context(), open.ID)
	if len(got.RelatedItems) != 1 || got.RelatedItems[0].Number != allowed.Number {
		t.Fatalf("related not saved: %+v", got.RelatedItems)
	}
}

func TestRelatedPeerAddAllowedForMember(t *testing.T) {
	m, open, _, allowed, sess := relatedACLFixture(t)
	h := NewHandler(m)
	body := `{"relatedItems":[{"kind":"item","number":` + strconv.FormatInt(allowed.Number, 10) + `,"projectId":1}]}`
	w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), body, sess.ID)
	if w.Code != 200 {
		t.Fatalf("member add: %d %s", w.Code, w.Body)
	}
	got, _ := m.GetItem(t.Context(), open.ID)
	if len(got.RelatedItems) != 1 || got.RelatedItems[0].Number != allowed.Number {
		t.Fatalf("related not saved: %+v", got.RelatedItems)
	}
}

func TestRelatedPeerAddGetFailureReturns500(t *testing.T) {
	m, open, secret, _, sess := relatedACLFixture(t)
	h := NewHandler(relatedGetByNumberFailRepo{memoryRepo: m, fail: errors.New("get-by-number-boom")})
	body := `{"relatedItems":[{"kind":"item","number":` + strconv.FormatInt(secret.Number, 10) + `,"projectId":1}]}`
	w := requestWithCookie(h, "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), body, sess.ID)
	if w.Code != 500 {
		t.Fatalf("add get fail: %d %s", w.Code, w.Body)
	}
	got, _ := m.GetItem(t.Context(), open.ID)
	if len(got.RelatedItems) != 0 {
		t.Fatalf("related updated on get fail: %+v", got.RelatedItems)
	}
}
