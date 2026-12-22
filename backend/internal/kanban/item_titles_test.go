package kanban

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestItemTitlesReturnsOnlyViewableLivingItemsOfTheProject(t *testing.T) {
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	m.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})
	create := func(title string) Item {
		card, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: title, Description: "d"})
		if err != nil {
			t.Fatal(err)
		}
		return card
	}
	open, hidden, allowed, gone := create("open"), create("hidden"), create("allowed"), create("gone")
	for _, card := range []Item{hidden, allowed} {
		card.ViewAccess, card.EditAccess = ViewAccessRestricted, EditAccessRestricted
		m.cards[card.ID] = card
	}
	m.aclEntries[hidden.ID] = ItemACL{ViewUserIDs: []int64{1}}
	m.aclEntries[allowed.ID] = ItemACL{ViewUserIDs: []int64{2}}
	if err := m.DeleteItem(t.Context(), gone.ID); err != nil {
		t.Fatal(err)
	}
	project := strconv.FormatInt(m.cardProjectID(open), 10)
	numbers := []string{}
	for _, card := range []Item{allowed, hidden, open, gone, open} {
		numbers = append(numbers, strconv.FormatInt(card.Number, 10))
	}
	archived := m.cards[open.ID]
	now := time.Now().UTC()
	archived.ArchivedAt = &now
	m.cards[open.ID] = archived
	h := NewHandler(m)
	get := func(pid string) []itemTitle {
		w := requestWithCookie(h, "GET", "/api/item-titles?projectId="+pid+"&numbers="+strings.Join(numbers, ",")+",999", "", "mem-sess")
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		var got struct{ Items []itemTitle }
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Items == nil {
			t.Fatalf("%v %s", err, w.Body)
		}
		return got.Items
	}
	want := []itemTitle{{open.Number, "open"}, {allowed.Number, "allowed"}}
	if got := get(project); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := get("999999"); len(got) != 0 {
		t.Fatalf("other project: %+v", got)
	}
}

func TestItemTitlesRejectsBadQueries(t *testing.T) {
	h := NewHandler(fresh())
	limit := strings.TrimSuffix(strings.Repeat("1,", 100), ",")
	if w := request(h, "GET", "/api/item-titles?projectId=1&numbers="+limit, ""); w.Code != 200 {
		t.Fatalf("100 numbers: %d %s", w.Code, w.Body)
	}
	many := strings.TrimSuffix(strings.Repeat("1,", 101), ",")
	for _, query := range []string{
		"numbers=1", "projectId=0&numbers=1", "projectId=x&numbers=1", "projectId=1&projectId=2&numbers=1",
		"projectId=1", "projectId=1&numbers=", "projectId=1&numbers=0", "projectId=1&numbers=-1",
		"projectId=1&numbers=a", "projectId=1&numbers=1,", "projectId=1&numbers=" + many,
	} {
		if w := request(h, "GET", "/api/item-titles?"+query, ""); w.Code != 400 {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body)
		}
	}
}

func TestItemTitlesRequiresASessionAndRefusesProjectKeys(t *testing.T) {
	w := requestWithCookie(NewHandler(fresh()), "GET", "/api/item-titles?projectId=1&numbers=1", "", "nope")
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	if allowsProjectKey("GET /api/item-titles") {
		t.Fatal("project keys must not reach item titles")
	}
}

func TestItemTitlesPeerQueryReadsTheTitleFromMySQL(t *testing.T) {
	repo := MySQLRepository{DB: mysqlTestDB(t, "")}
	column := mysqlColumnID(t, repo, "Todo")
	card, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: column, Title: "題名", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	key := RelatedPeerKey{ProjectID: card.ProjectID, Number: card.Number}
	peers, err := repo.ListRelatedPeersForView(t.Context(), []RelatedPeerKey{key})
	if err != nil || peers[key].Title != "題名" {
		t.Fatalf("%+v %v", peers, err)
	}
}
