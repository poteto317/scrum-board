package kanban

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestArchiveListFiltersByViewACL(t *testing.T) {
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	open, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "open archived", Description: "d"})
	secret, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "secret archived", Description: "d"})
	now := time.Now().UTC()
	open.ArchivedAt = &now
	secret.ArchivedAt = &now
	secret.ViewAccess = ViewAccessRestricted
	secret.EditAccess = EditAccessRestricted
	m.cards[open.ID] = open
	m.cards[secret.ID] = secret
	m.aclEntries[secret.ID] = ItemACL{ViewUserIDs: []int64{1}}

	sess := Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	h := NewHandler(m)

	w := requestWithCookie(h, "GET", "/api/archive?projectId=1", "", sess.ID)
	if w.Code != 200 {
		t.Fatalf("archive list: %d %s", w.Code, w.Body)
	}
	var body struct {
		Items      []Item `json:"items"`
		NextBefore int64  `json:"nextBefore"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, it := range body.Items {
		if it.ID == secret.ID {
			t.Fatal("restricted archived item leaked")
		}
	}
	found := false
	for _, it := range body.Items {
		if it.ID == open.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("open archived item missing")
	}
}

func TestArchiveListACLEmptyPageKeepsNextBefore(t *testing.T) {
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	now := time.Now().UTC()
	secret, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "secret archived", Description: "d"})
	secret.ArchivedAt = &now
	secret.ViewAccess = ViewAccessRestricted
	secret.EditAccess = EditAccessRestricted
	m.cards[secret.ID] = secret
	m.aclEntries[secret.ID] = ItemACL{ViewUserIDs: []int64{1}}
	open, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "older open", Description: "d"})
	older := now.Add(-time.Hour)
	open.ArchivedAt = &older
	m.cards[open.ID] = open

	sess := Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	h := NewHandler(m)
	// newest is secret-only; with limit=1 the page items are empty after ACL but nextBefore remains
	w := requestWithCookie(h, "GET", "/api/archive?projectId=1&limit=1", "", sess.ID)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var body struct {
		Items      []Item `json:"items"`
		NextBefore int64  `json:"nextBefore"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 0 {
		t.Fatalf("want empty visible page, got %+v", body.Items)
	}
	if body.NextBefore != secret.ID {
		t.Fatalf("nextBefore=%d want %d", body.NextBefore, secret.ID)
	}
}

func TestUnarchiveNotFoundAndACL(t *testing.T) {
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	active, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "active", Description: "d"})
	archived, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "archived", Description: "d"})
	now := time.Now().UTC()
	archived.ArchivedAt = &now
	archived.ViewAccess = ViewAccessRestricted
	archived.EditAccess = EditAccessRestricted
	m.cards[archived.ID] = archived
	m.aclEntries[archived.ID] = ItemACL{ViewUserIDs: []int64{1}, EditUserIDs: []int64{1}}

	sess := Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	h := NewHandler(m)

	w := requestWithCookie(h, "POST", fmt.Sprintf("/api/items/%d/unarchive?projectId=1", active.ID), "", HandlerTestSessionID)
	if w.Code != 404 {
		t.Fatalf("unarchive active: %d %s", w.Code, w.Body)
	}
	w = requestWithCookie(h, "POST", fmt.Sprintf("/api/items/%d/unarchive?projectId=1", archived.ID), "", sess.ID)
	if w.Code != 403 {
		t.Fatalf("unarchive without edit ACL: %d %s", w.Code, w.Body)
	}
	w = requestWithCookie(h, "POST", fmt.Sprintf("/api/items/%d/unarchive?projectId=1", archived.ID), "", HandlerTestSessionID)
	if w.Code != 200 {
		t.Fatalf("admin unarchive: %d %s", w.Code, w.Body)
	}
	got, err := m.GetItem(t.Context(), archived.ID)
	if err != nil || got.ArchivedAt != nil || got.DoneAt == nil {
		t.Fatalf("restored = %+v err=%v", got, err)
	}
}

func TestArchivedItemWriteReturns409(t *testing.T) {
	m := fresh()
	card, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "archived", Description: "d"})
	now := time.Now().UTC()
	card.ArchivedAt = &now
	m.cards[card.ID] = card
	h := NewHandler(m)
	path := "/api/items/" + strconv.FormatInt(card.ID, 10)
	w := request(h, "PATCH", path, `{"title":"nope"}`)
	if w.Code != 409 {
		t.Fatalf("patch archived: %d %s", w.Code, w.Body)
	}
}

func TestArchiveDoneItemsBatchesOver100(t *testing.T) {
	m := fresh()
	cutoff := time.Now().UTC().Add(-archiveAfterDone - time.Minute)
	const n = archiveBatchSize + 1
	for i := 0; i < n; i++ {
		item, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: fmt.Sprintf("due-%d", i), Description: "d"})
		if err != nil {
			t.Fatal(err)
		}
		item.DoneAt = &cutoff
		m.cards[item.ID] = item
	}
	young, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "young", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	youngDone := time.Now().UTC().Add(-time.Hour)
	young.DoneAt = &youngDone
	m.cards[young.ID] = young

	archived, err := m.ArchiveDoneItems(t.Context())
	if err != nil || archived != n {
		t.Fatalf("ArchiveDoneItems() = %d, %v; want %d", archived, err, n)
	}
	listed, _, err := m.ListArchivedItems(t.Context(), 1, maxArchiveListLimit, 0)
	if err != nil || len(listed) != n {
		t.Fatalf("ListArchivedItems len=%d err=%v; want %d", len(listed), err, n)
	}
	if got, _ := m.GetItem(t.Context(), young.ID); got.ArchivedAt != nil {
		t.Fatal("young item should not be archived")
	}
}

func TestArchiveSkipsNilDoneAt(t *testing.T) {
	m := fresh()
	oldDone := time.Now().UTC().Add(-archiveAfterDone - time.Minute)
	unknown, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "unknown", Description: "d"})
	unknown.DoneAt = nil
	m.cards[unknown.ID] = unknown
	due, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "due", Description: "d"})
	due.DoneAt = &oldDone
	m.cards[due.ID] = due

	archived, err := m.ArchiveDoneItems(t.Context())
	if err != nil || archived != 1 {
		t.Fatalf("ArchiveDoneItems() = %d, %v; want 1", archived, err)
	}
	if got, _ := m.GetItem(t.Context(), unknown.ID); got.ArchivedAt != nil {
		t.Fatal("nil done_at must not be archived")
	}
	if got, _ := m.GetItem(t.Context(), due.ID); got.ArchivedAt == nil {
		t.Fatal("due item must be archived")
	}
}

func TestArchiveHandlesCloseItemsLikeDoneItemsAndRestoresThemToClose(t *testing.T) {
	m := fresh()
	m.columns = append(m.columns, Column{ID: 4, Name: "Close", Position: 3})
	oldDone := time.Now().UTC().Add(-archiveAfterDone - time.Minute)
	closed, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 4, Title: "closed", Description: "d"})
	closed.DoneAt = &oldDone
	m.cards[closed.ID] = closed
	doing, _ := m.CreateItem(t.Context(), ItemInput{ColumnID: 2, Title: "doing", Description: "d"})
	doing.DoneAt = &oldDone // a stale value must not archive an unfinished item
	m.cards[doing.ID] = doing

	archived, err := m.ArchiveDoneItems(t.Context())
	if err != nil || archived != 1 {
		t.Fatalf("ArchiveDoneItems() = %d, %v; want 1 (the Close item)", archived, err)
	}
	if got, _ := m.GetItem(t.Context(), closed.ID); got.ArchivedAt == nil {
		t.Fatal("the old Close item must be archived")
	}
	if got, _ := m.GetItem(t.Context(), doing.ID); got.ArchivedAt != nil {
		t.Fatal("an item that is not in Done or Close must not be archived")
	}
	restored, err := m.RestoreArchivedItem(t.Context(), closed.ID, closed.ProjectID)
	if err != nil || restored.ColumnID != 4 || restored.ArchivedAt != nil {
		t.Fatalf("restored item = %+v, %v; want it back in Close", restored, err)
	}
}

func TestArchiveListTrimsDescriptionAndDropSolution(t *testing.T) {
	long := strings.Repeat("あ", listDescriptionRunes+50)
	m := fresh()
	card, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "archived long", Description: long, Solution: "sol"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	card.ArchivedAt = &now
	m.cards[card.ID] = card
	h := NewHandler(m)

	w := request(h, "GET", "/api/archive?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("archive list: %d %s", w.Code, w.Body)
	}
	var body struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var got *Item
	for i := range body.Items {
		if body.Items[i].ID == card.ID {
			got = &body.Items[i]
		}
	}
	if got == nil {
		t.Fatal("archived item missing")
	}
	if n := len([]rune(got.Description)); n != listDescriptionRunes {
		t.Fatalf("description runes=%d", n)
	}
	if got.Solution != "" {
		t.Fatalf("solution=%q", got.Solution)
	}

	w = request(h, "GET", "/api/items/"+strconv.FormatInt(card.ID, 10), "")
	if w.Code != 200 {
		t.Fatalf("detail: %d %s", w.Code, w.Body)
	}
	var full Item
	if err := json.Unmarshal(w.Body.Bytes(), &full); err != nil {
		t.Fatal(err)
	}
	if full.Description != long || full.Solution != "sol" {
		t.Fatalf("detail is trimmed: desc runes=%d solution=%q", len([]rune(full.Description)), full.Solution)
	}
}

func TestArchiveListRejectsBadBeforeAndPaginates(t *testing.T) {
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	now := time.Now().UTC()
	var ids []int64
	for i := 0; i < 3; i++ {
		it, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 3, Title: "a", Description: "d"})
		if err != nil {
			t.Fatal(err)
		}
		it.ArchivedAt = &now
		m.cards[it.ID] = it
		ids = append(ids, it.ID)
	}
	sess := Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	h := NewHandler(m)
	bad := requestWithCookie(h, "GET", "/api/archive?projectId=1&before=0", "", sess.ID)
	if bad.Code != 400 {
		t.Fatalf("before=0: %d %s", bad.Code, bad.Body)
	}
	w := requestWithCookie(h, "GET", "/api/archive?projectId=1&limit=2", "", sess.ID)
	if w.Code != 200 {
		t.Fatalf("page1: %d %s", w.Code, w.Body)
	}
	var page1 struct {
		Items      []Item `json:"items"`
		NextBefore int64  `json:"nextBefore"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page1); err != nil {
		t.Fatal(err)
	}
	if len(page1.Items) != 2 || page1.NextBefore == 0 {
		t.Fatalf("%+v", page1)
	}
	w2 := requestWithCookie(h, "GET", "/api/archive?projectId=1&limit=2&before="+strconv.FormatInt(page1.NextBefore, 10), "", sess.ID)
	if w2.Code != 200 {
		t.Fatalf("page2: %d %s", w2.Code, w2.Body)
	}
}
