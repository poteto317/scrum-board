package kanban

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// roadmapBatchFixture is a project created for the test; its roadmap nodes and links are removed at the start
// and the end, so the number of linked items is exactly what the test creates.
type roadmapBatchFixture struct {
	r         MySQLRepository
	projectID int64
}

func newRoadmapBatchFixture(t *testing.T) roadmapBatchFixture {
	t.Helper()
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustInit(t, r)
	project, err := r.CreateProject(context.Background(), fmt.Sprintf("roadmap-batch-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	f := roadmapBatchFixture{r: r, projectID: project.ID}
	f.clearRoadmap(t)
	t.Cleanup(func() { f.clearRoadmap(t) })
	return f
}

func (f roadmapBatchFixture) clearRoadmap(t *testing.T) {
	t.Helper()
	for _, q := range []string{
		`DELETE FROM roadmap_node_items WHERE node_id IN (SELECT id FROM roadmap_nodes WHERE project_id=?)`,
		`DELETE FROM roadmap_nodes WHERE project_id=?`,
	} {
		if _, err := f.r.DB.Exec(q, f.projectID); err != nil {
			t.Fatal(err)
		}
	}
}

func (f roadmapBatchFixture) newItem(t *testing.T, title string) Item {
	t.Helper()
	pid := f.projectID
	it, err := f.r.CreateItem(context.Background(), ItemInput{ColumnID: columnIn(t, f.r, pid, "Todo"), Title: title, ProjectID: &pid})
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// newNode creates a node linking the given items.
func (f roadmapBatchFixture) newNode(t *testing.T, title string, items ...Item) RoadmapNodeRecord {
	t.Helper()
	ctx := context.Background()
	node, err := f.r.CreateRoadmapNode(ctx, f.projectID, RoadmapNodeInput{Title: title})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) > 0 {
		numbers := make([]int64, len(items))
		for i, it := range items {
			numbers[i] = it.Number
		}
		if err = f.r.ReplaceRoadmapNodeItems(ctx, f.projectID, node.ID, numbers); err != nil {
			t.Fatal(err)
		}
	}
	return node
}

func (f roadmapBatchFixture) export(t *testing.T, sessionID string) (int, DrawMyMapDocument) {
	t.Helper()
	h := NewHandler(f.r)
	w := requestWithCookie(h, "GET", fmt.Sprintf("/api/roadmap-export?projectId=%d", f.projectID), "", sessionID)
	var doc DrawMyMapDocument
	if w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, doc
}

// sameLinks compares link lists treating an empty list and a missing one as equal.
func sameLinks(a, b []RoadmapItemLink) bool {
	return len(a) == len(b) && (len(a) == 0 || slices.Equal(a, b))
}

func TestMySQLRoadmapBatchLinksMatchPerNodeReads(t *testing.T) {
	f := newRoadmapBatchFixture(t)
	ctx := context.Background()
	a, b, c, d := f.newItem(t, "link-a"), f.newItem(t, "link-b"), f.newItem(t, "link-c"), f.newItem(t, "link-d")
	n1 := f.newNode(t, "no links")
	n2 := f.newNode(t, "one link", a)
	n3 := f.newNode(t, "shared and more", c, a, b, d) // a is also linked from n2
	if _, err := f.r.DB.Exec(`UPDATE items SET deleted_at=NOW(6) WHERE id=?`, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.DB.Exec(`UPDATE items SET archived_at=NOW(6) WHERE id=?`, d.ID); err != nil {
		t.Fatal(err)
	}
	nodeIDs := []int64{n1.ID, n2.ID, n3.ID, n2.ID} // repeated id: read once
	got, err := f.r.ListRoadmapItemLinksForNodes(ctx, nodeIDs)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{n1.ID, n2.ID, n3.ID} {
		want, err := f.r.ListRoadmapItemLinks(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if !sameLinks(got[id], want) {
			t.Fatalf("node %d: batch=%+v per-node=%+v", id, got[id], want)
		}
	}
	if _, has := got[n1.ID]; has {
		t.Fatalf("a node without links must have no key: %+v", got)
	}
	var sawDeleted, sawArchived bool
	for _, l := range got[n3.ID] {
		sawDeleted = sawDeleted || l.Deleted
		sawArchived = sawArchived || l.Archived
	}
	if !sawDeleted || !sawArchived {
		t.Fatalf("trashed and archived links must still be reported: %+v", got[n3.ID])
	}
	if empty, err := f.r.ListRoadmapItemLinksForNodes(ctx, nil); err != nil || len(empty) != 0 {
		t.Fatalf("no nodes: %v %v", empty, err)
	}
}

func TestMySQLListItemACLByIDsReadsLivingItemsOnly(t *testing.T) {
	f := newRoadmapBatchFixture(t)
	ctx := context.Background()
	live, trashed, archived, blank := f.newItem(t, "acl-live"), f.newItem(t, "acl-trashed"), f.newItem(t, "acl-archived"), f.newItem(t, "acl-blank")
	for q, id := range map[string]int64{
		`UPDATE items SET deleted_at=NOW(6) WHERE id=?`:  trashed.ID,
		`UPDATE items SET archived_at=NOW(6) WHERE id=?`: archived.ID,
		`UPDATE items SET view_access='' WHERE id=?`:     blank.ID,
	} {
		if _, err := f.r.DB.Exec(q, id); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.r.ListItemACLByIDs(ctx, []int64{live.ID, trashed.ID, archived.ID, blank.ID, live.ID + 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if _, has := got[trashed.ID]; has {
		t.Fatal("a trashed item must not be returned")
	}
	if _, has := got[archived.ID]; !has {
		t.Fatal("an archived item must be returned")
	}
	if got[blank.ID].ViewAccess != ViewAccessOpen {
		t.Fatalf("an empty view_access reads as open, got %q", got[blank.ID].ViewAccess)
	}
	if len(got) != 3 {
		t.Fatalf("got %d items, want 3 (live, archived, blank): %+v", len(got), got)
	}
}

// Both batch reads must add exactly one statement when the ids cross relatedPeerBatchSize.
func TestMySQLRoadmapBatchReadsAreChunked(t *testing.T) {
	f := newRoadmapBatchFixture(t)
	ctx := context.Background()
	total := relatedPeerBatchSize + 1
	items := make([]Item, total)
	nodeIDs := make([]int64, total)
	itemIDs := make([]int64, total)
	for i := range items {
		items[i] = f.newItem(t, fmt.Sprintf("chunk-%03d", i))
		nodeIDs[i] = f.newNode(t, fmt.Sprintf("chunk-node-%03d", i), items[i]).ID
		itemIDs[i] = items[i].ID
	}
	f.r.DB.SetMaxOpenConns(1) // a read that keeps its rows open while it queries again hangs here
	t.Cleanup(func() { f.r.DB.SetMaxOpenConns(0) })

	var links map[int64][]RoadmapItemLink
	oneChunk := statements(t, f.r, func() {
		var err error
		if links, err = f.r.ListRoadmapItemLinksForNodes(ctx, nodeIDs[:relatedPeerBatchSize]); err != nil {
			t.Fatal(err)
		}
	})
	twoChunks := statements(t, f.r, func() {
		var err error
		if links, err = f.r.ListRoadmapItemLinksForNodes(ctx, nodeIDs); err != nil {
			t.Fatal(err)
		}
	})
	if twoChunks-oneChunk != 1 {
		t.Fatalf("ListRoadmapItemLinksForNodes: %d ids took %d statements, %d ids took %d; want exactly one more", total, twoChunks, relatedPeerBatchSize, oneChunk)
	}
	for i, id := range nodeIDs {
		if len(links[id]) != 1 || links[id][0].ItemID != itemIDs[i] {
			t.Fatalf("node %d (index %d): %+v", id, i, links[id])
		}
	}

	var byID map[int64]Item
	oneChunk = statements(t, f.r, func() {
		var err error
		if byID, err = f.r.ListItemACLByIDs(ctx, itemIDs[:relatedPeerBatchSize]); err != nil {
			t.Fatal(err)
		}
	})
	twoChunks = statements(t, f.r, func() {
		var err error
		if byID, err = f.r.ListItemACLByIDs(ctx, itemIDs); err != nil {
			t.Fatal(err)
		}
	})
	if twoChunks-oneChunk != 1 || len(byID) != total {
		t.Fatalf("ListItemACLByIDs: %d ids took %d statements, %d ids took %d (want one more); returned %d items", total, twoChunks, relatedPeerBatchSize, oneChunk, len(byID))
	}
}

// A member who is on the allowlist of the 200th and 201st item (ids ascending) sees both in the export;
// a member who is not on it sees neither. This is the seam between the two ListACLEntriesForItems calls.
func TestMySQLRoadmapExportAllowlistsAcrossTheChunkBoundary(t *testing.T) {
	f := newRoadmapBatchFixture(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	listed, err := f.r.CreateUser(ctx, UserCreateInput{LoginName: fmt.Sprintf("rbatch-in-%d", stamp), Password: "pw-for-test-1", DisplayName: "in", Role: RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	unlisted, err := f.r.CreateUser(ctx, UserCreateInput{LoginName: fmt.Sprintf("rbatch-out-%d", stamp), Password: "pw-for-test-2", DisplayName: "out", Role: RoleMember})
	if err != nil {
		t.Fatal(err)
	}
	sessionOf := func(u User) string {
		joinProjects(t, f.r, u, f.projectID)
		s, err := f.r.CreateSession(ctx, u.ID, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		return s.ID
	}

	total := relatedPeerBatchSize + 1
	items := make([]Item, total)
	for i := range items {
		items[i] = f.newItem(t, fmt.Sprintf("bound-%03d", i))
	}
	slices.SortFunc(items, func(a, b Item) int { return cmpCompare64(a.ID, b.ID) }) // index i is the (i+1)th id ascending
	f.newNode(t, "all items", items...)
	edge := []Item{items[relatedPeerBatchSize-1], items[relatedPeerBatchSize]} // the 200th and the 201st
	for _, it := range edge {
		if _, err = f.r.ReplaceItemACL(ctx, it.ID, ViewAccessRestricted, EditAccessOpen, []int64{listed.ID}, nil); err != nil {
			t.Fatal(err)
		}
	}

	code, doc := f.export(t, sessionOf(listed))
	if code != 200 || len(doc.Nodes) != 1 {
		t.Fatalf("listed viewer: code=%d nodes=%d", code, len(doc.Nodes))
	}
	for _, it := range edge {
		if !strings.Contains(doc.Nodes[0].Note, it.Title) {
			t.Fatalf("the listed viewer must see %q (an allowlist at the chunk boundary was dropped)", it.Title)
		}
	}
	code, doc = f.export(t, sessionOf(unlisted))
	if code != 200 || len(doc.Nodes) != 1 {
		t.Fatalf("unlisted viewer: code=%d nodes=%d", code, len(doc.Nodes))
	}
	for _, it := range edge {
		if strings.Contains(doc.Nodes[0].Note, it.Title) {
			t.Fatalf("the unlisted viewer must not see %q", it.Title)
		}
	}
	if !strings.Contains(doc.Nodes[0].Note, items[0].Title) {
		t.Fatal("open items stay visible to the unlisted viewer")
	}
}

// The whole export runs the same number of statements for 2 nodes as for 20.
func TestMySQLRoadmapExportStatementCountDoesNotGrowWithNodes(t *testing.T) {
	f := newRoadmapBatchFixture(t)
	secret := f.newItem(t, "count-restricted")
	if _, err := f.r.ReplaceItemACL(context.Background(), secret.ID, ViewAccessRestricted, EditAccessOpen, []int64{1}, nil); err != nil {
		t.Fatal(err)
	}
	f.newNode(t, "count-node-0", secret)
	f.newNode(t, "count-node-1", f.newItem(t, "count-open-1"))
	f.r.DB.SetMaxOpenConns(1) // an export that keeps rows open while it queries again hangs here
	t.Cleanup(func() { f.r.DB.SetMaxOpenConns(0) })

	// The goroutine only issues the request; every t.Fatal stays on the test goroutine.
	measure := func() int64 {
		before := sessionCounter(t, f.r, "Questions")
		done := make(chan int, 1)
		go func() {
			done <- requestWithCookie(NewHandler(f.r), "GET", fmt.Sprintf("/api/roadmap-export?projectId=%d", f.projectID), "", HandlerTestSessionID).Code
		}()
		select {
		case code := <-done:
			if code != 200 {
				t.Fatalf("export: %d", code)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("the export did not finish on a single connection")
		}
		return sessionCounter(t, f.r, "Questions") - before
	}
	few := measure()
	f.r.DB.SetMaxOpenConns(0) // creating data needs no single-connection limit
	for i := 2; i < 20; i++ {
		f.newNode(t, fmt.Sprintf("count-node-%d", i), f.newItem(t, fmt.Sprintf("count-open-%d", i)))
	}
	f.r.DB.SetMaxOpenConns(1)
	many := measure()
	if few != many {
		t.Fatalf("the export ran %d statements for 2 nodes and %d for 20: the count must not depend on the node count", few, many)
	}
}
