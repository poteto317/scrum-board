package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// countingRoadmapRepo counts the roadmap reads, records the id lists handed to the batch reads, and injects their
// failures. Only GetItem is counted by memoryRepo itself (getItemCalls).
type countingRoadmapRepo struct {
	*memoryRepo
	mu           sync.Mutex
	linkCalls    int // ListRoadmapItemLinks (per node)
	forNodeCalls int // ListRoadmapItemLinksForNodes
	itemACLCalls int // ListItemACLByIDs
	itemACLArgs  [][]int64
	entryArgs    [][]int64
	failLinks    error
	failItemACL  error
	failEntries  error
}

func (c *countingRoadmapRepo) ListRoadmapItemLinks(ctx context.Context, nodeID int64) ([]RoadmapItemLink, error) {
	c.mu.Lock()
	c.linkCalls++
	c.mu.Unlock()
	return c.memoryRepo.ListRoadmapItemLinks(ctx, nodeID)
}

func (c *countingRoadmapRepo) ListRoadmapItemLinksForNodes(ctx context.Context, nodeIDs []int64) (map[int64][]RoadmapItemLink, error) {
	c.mu.Lock()
	c.forNodeCalls++
	c.mu.Unlock()
	if c.failLinks != nil {
		return nil, c.failLinks
	}
	return c.memoryRepo.ListRoadmapItemLinksForNodes(ctx, nodeIDs)
}

func (c *countingRoadmapRepo) ListItemACLByIDs(ctx context.Context, ids []int64) (map[int64]Item, error) {
	c.mu.Lock()
	c.itemACLCalls++
	c.itemACLArgs = append(c.itemACLArgs, slices.Clone(ids))
	c.mu.Unlock()
	if c.failItemACL != nil {
		return nil, c.failItemACL
	}
	return c.memoryRepo.ListItemACLByIDs(ctx, ids)
}

func (c *countingRoadmapRepo) ListACLEntriesForItems(ctx context.Context, ids []int64) (map[int64]ItemACL, error) {
	c.mu.Lock()
	c.entryArgs = append(c.entryArgs, slices.Clone(ids))
	c.mu.Unlock()
	if c.failEntries != nil {
		return nil, c.failEntries
	}
	return c.memoryRepo.ListACLEntriesForItems(ctx, ids)
}

// seedRoadmapNodes creates `nodes` nodes in project 1; node i links the items perNode[i] (item numbers).
func seedRoadmapNodes(t *testing.T, r *memoryRepo, perNode [][]int64) {
	t.Helper()
	ctx := context.Background()
	for i, numbers := range perNode {
		node, err := r.CreateRoadmapNode(ctx, 1, RoadmapNodeInput{Title: fmt.Sprintf("ExportNodeTitle-%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		if len(numbers) == 0 {
			continue
		}
		if err = r.ReplaceRoadmapNodeItems(ctx, 1, node.ID, numbers); err != nil {
			t.Fatal(err)
		}
	}
}

func seedExportItems(t *testing.T, r *memoryRepo, n int) []Item {
	t.Helper()
	items := make([]Item, 0, n)
	for i := 0; i < n; i++ {
		it, err := r.CreateItem(context.Background(), ItemInput{ColumnID: 3, Title: fmt.Sprintf("export-item-%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, it)
	}
	return items
}

func numbersOf(items []Item) []int64 {
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = it.Number
	}
	return out
}

func exportWithCounter(t *testing.T, nodes int, itemsPerNode int) (*countingRoadmapRepo, int) {
	t.Helper()
	r := fresh()
	items := seedExportItems(t, r, nodes*itemsPerNode)
	perNode := make([][]int64, nodes)
	for i := range perNode {
		perNode[i] = numbersOf(items[i*itemsPerNode : (i+1)*itemsPerNode])
	}
	seedRoadmapNodes(t, r, perNode)
	c := &countingRoadmapRepo{memoryRepo: r}
	w := request(NewHandler(c), "GET", "/api/roadmap-export?projectId=1", "")
	return c, w.Code
}

func TestRoadmapExportBatchReadsDoNotGrowWithNodes(t *testing.T) {
	for _, nodes := range []int{2, 20} {
		t.Run(fmt.Sprintf("%d nodes", nodes), func(t *testing.T) {
			c, code := exportWithCounter(t, nodes, 1)
			if code != 200 {
				t.Fatalf("export: %d", code)
			}
			if c.linkCalls != 0 || c.memoryRepo.getItemCalls.Load() != 0 {
				t.Fatalf("per-node reads: ListRoadmapItemLinks=%d GetItem=%d, want 0 and 0", c.linkCalls, c.memoryRepo.getItemCalls.Load())
			}
			if c.forNodeCalls != 1 || c.itemACLCalls != 1 || len(c.entryArgs) != 1 {
				t.Fatalf("batch reads: forNodes=%d itemACL=%d entries=%d, want 1 each", c.forNodeCalls, c.itemACLCalls, len(c.entryArgs))
			}
		})
	}
}

func TestRoadmapExportBatchSkipsReadsThatHaveNothingToRead(t *testing.T) {
	t.Run("no nodes", func(t *testing.T) {
		c, code := exportWithCounter(t, 0, 0)
		if code != 200 || c.forNodeCalls != 0 || c.itemACLCalls != 0 || len(c.entryArgs) != 0 {
			t.Fatalf("code=%d forNodes=%d itemACL=%d entries=%d", code, c.forNodeCalls, c.itemACLCalls, len(c.entryArgs))
		}
	})
	t.Run("nodes without links", func(t *testing.T) {
		r := fresh()
		seedRoadmapNodes(t, r, [][]int64{nil, nil})
		c := &countingRoadmapRepo{memoryRepo: r}
		w := request(NewHandler(c), "GET", "/api/roadmap-export?projectId=1", "")
		if w.Code != 200 || c.forNodeCalls != 1 || c.itemACLCalls != 0 || len(c.entryArgs) != 0 {
			t.Fatalf("code=%d forNodes=%d itemACL=%d entries=%d", w.Code, c.forNodeCalls, c.itemACLCalls, len(c.entryArgs))
		}
	})
}

func TestRoadmapExportBatchPassesEachItemOnceInAscendingOrder(t *testing.T) {
	r := fresh()
	items := seedExportItems(t, r, 3)
	// item 0 and 1 are linked from two nodes each, in different orders.
	seedRoadmapNodes(t, r, [][]int64{
		{items[2].Number, items[0].Number, items[1].Number},
		{items[1].Number, items[0].Number},
	})
	c := &countingRoadmapRepo{memoryRepo: r}
	if w := request(NewHandler(c), "GET", "/api/roadmap-export?projectId=1", ""); w.Code != 200 {
		t.Fatalf("export: %d", w.Code)
	}
	want := []int64{items[0].ID, items[1].ID, items[2].ID}
	slices.Sort(want)
	for name, args := range map[string][][]int64{"ListItemACLByIDs": c.itemACLArgs, "ListACLEntriesForItems": c.entryArgs} {
		if len(args) != 1 || !slices.Equal(args[0], want) {
			t.Fatalf("%s args=%v, want one call with %v", name, args, want)
		}
	}
}

func TestRoadmapExportBatchFailsTheWholeExportWhenABatchReadFails(t *testing.T) {
	boom := errors.New("boom")
	cases := map[string]func(c *countingRoadmapRepo){
		"links":       func(c *countingRoadmapRepo) { c.failLinks = boom },
		"item access": func(c *countingRoadmapRepo) { c.failItemACL = boom },
		"acl entries": func(c *countingRoadmapRepo) { c.failEntries = boom },
	}
	for name, inject := range cases {
		t.Run(name, func(t *testing.T) {
			r := fresh()
			items := seedExportItems(t, r, 1)
			seedRoadmapNodes(t, r, [][]int64{numbersOf(items)})
			c := &countingRoadmapRepo{memoryRepo: r}
			inject(c)
			w := request(NewHandler(c), "GET", "/api/roadmap-export?projectId=1", "")
			if w.Code != 500 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if strings.Contains(w.Body.String(), "ExportNodeTitle") {
				t.Fatalf("partial export leaked into the error response: %s", w.Body.String())
			}
		})
	}
}

func TestRoadmapExportBatchSplitsAccessEntriesAt200Items(t *testing.T) {
	r := fresh()
	items := seedExportItems(t, r, 201)
	perNode := [][]int64{numbersOf(items[:67]), numbersOf(items[67:134]), numbersOf(items[134:])}
	seedRoadmapNodes(t, r, perNode)
	c := &countingRoadmapRepo{memoryRepo: r}
	if w := request(NewHandler(c), "GET", "/api/roadmap-export?projectId=1", ""); w.Code != 200 {
		t.Fatalf("export: %d", w.Code)
	}
	if len(c.entryArgs) != 2 {
		t.Fatalf("ListACLEntriesForItems calls=%d, want 2 (201 ids at 200 per call)", len(c.entryArgs))
	}
	var union []int64
	for _, args := range c.entryArgs {
		if len(args) > relatedPeerBatchSize {
			t.Fatalf("one call carried %d ids, limit %d", len(args), relatedPeerBatchSize)
		}
		union = append(union, args...)
	}
	slices.Sort(union)
	var want []int64
	for _, it := range items {
		want = append(want, it.ID)
	}
	slices.Sort(want)
	if !slices.Equal(union, want) {
		t.Fatalf("the calls together covered %d ids, want all %d", len(union), len(want))
	}
}

// addExportMember adds a member and a session for them to the memory repo.
func addExportMember(r *memoryRepo, id int64, sessionID string) {
	hash, _ := HashPassword("x")
	r.users = append(r.users, User{ID: id, LoginName: sessionID, DisplayName: sessionID, PasswordHash: hash, Role: RoleMember})
	r.putSession(Session{ID: sessionID, UserID: id, ExpiresAt: time.Now().UTC().Add(time.Hour)})
}

// restrictExportItem makes the item visible only to its allowlist.
func restrictExportItem(r *memoryRepo, it Item, viewUserIDs ...int64) {
	c := r.cards[it.ID]
	c.ViewAccess = ViewAccessRestricted
	r.cards[it.ID] = c
	r.aclEntries[it.ID] = ItemACL{ViewUserIDs: viewUserIDs}
}

func exportNoteOf(t *testing.T, h http.Handler, sessionID, nodeLabel string) string {
	t.Helper()
	w := requestWithCookie(h, "GET", "/api/roadmap-export?projectId=1", "", sessionID)
	if w.Code != 200 {
		t.Fatalf("export: %d %s", w.Code, w.Body.String())
	}
	var doc DrawMyMapDocument
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		if n.Label == nodeLabel {
			return n.Note
		}
	}
	t.Fatalf("node %q not in the export", nodeLabel)
	return ""
}

// An item linked from several nodes is judged per viewer, and each node keeps only its own links.
func TestRoadmapExportBatchKeepsSharedItemsWithTheirOwnNodes(t *testing.T) {
	r := fresh()
	addExportMember(r, 2, "outsider")
	items := seedExportItems(t, r, 2)
	secret, plain := items[0], items[1]
	restrictExportItem(r, secret, 1) // only user 1 (admin) is listed
	seedRoadmapNodes(t, r, [][]int64{{secret.Number}, {secret.Number, plain.Number}, {plain.Number}})
	h := NewHandler(&countingRoadmapRepo{memoryRepo: r})

	if note := exportNoteOf(t, h, "outsider", "ExportNodeTitle-0"); strings.Contains(note, secret.Title) {
		t.Fatalf("node 0 leaked %q: %q", secret.Title, note)
	}
	note1 := exportNoteOf(t, h, "outsider", "ExportNodeTitle-1")
	if strings.Contains(note1, secret.Title) || !strings.Contains(note1, plain.Title) {
		t.Fatalf("node 1 must show only %q: %q", plain.Title, note1)
	}
	note2 := exportNoteOf(t, h, "outsider", "ExportNodeTitle-2")
	if !strings.Contains(note2, plain.Title) || strings.Contains(note2, secret.Title) {
		t.Fatalf("node 2 must show only its own item: %q", note2)
	}
	if note := exportNoteOf(t, h, HandlerTestSessionID, "ExportNodeTitle-0"); !strings.Contains(note, secret.Title) {
		t.Fatalf("the listed admin must see %q: %q", secret.Title, note)
	}
}

// An allowlist on the 200th and 201st item (ids ascending) reaches the viewer: the second ListACLEntriesForItems
// call's result is not dropped.
func TestRoadmapExportBatchAllowlistsAcrossTheChunkBoundary(t *testing.T) {
	r := fresh()
	addExportMember(r, 2, "listed")
	addExportMember(r, 3, "unlisted")
	items := seedExportItems(t, r, relatedPeerBatchSize+1)
	slices.SortFunc(items, func(a, b Item) int { return cmpCompare64(a.ID, b.ID) })
	edge := []Item{items[relatedPeerBatchSize-1], items[relatedPeerBatchSize]}
	for _, it := range edge {
		restrictExportItem(r, it, 2)
	}
	seedRoadmapNodes(t, r, [][]int64{numbersOf(items)})
	h := NewHandler(&countingRoadmapRepo{memoryRepo: r})

	listed := exportNoteOf(t, h, "listed", "ExportNodeTitle-0")
	unlisted := exportNoteOf(t, h, "unlisted", "ExportNodeTitle-0")
	for _, it := range edge {
		if !strings.Contains(listed, it.Title) {
			t.Fatalf("the listed viewer must see %q", it.Title)
		}
		if strings.Contains(unlisted, it.Title) {
			t.Fatalf("the unlisted viewer must not see %q", it.Title)
		}
	}
}
