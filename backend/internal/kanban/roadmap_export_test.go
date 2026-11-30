package kanban

import (
	"encoding/json"
	"testing"
	"time"
)

func TestBuildDrawMyMapDocumentStructure(t *testing.T) {
	verifiedAt := time.Date(2026, 11, 30, 6, 0, 0, 0, time.UTC)
	parentID := int64(1)
	doc := BuildDrawMyMapDocument(
		[]RoadmapNode{
			{
				ID: 1, Title: "Root", CanvasX: 10, CanvasY: 20, ParentID: nil,
				Status: RoadmapStatusIncomplete, Items: nil,
			},
			{
				ID: 2, Title: "Child", CanvasX: 0, CanvasY: 0, ParentID: &parentID,
				Status: RoadmapStatusItemsDone,
				Items: []RoadmapNodeItemSummary{
					{Number: 7, Title: "PBI-7", ColumnName: "Done"},
				},
			},
			{
				ID: 5, Title: "Verified", ParentID: nil,
				Status: RoadmapStatusVerified, VerifiedAt: &verifiedAt,
				Items: []RoadmapNodeItemSummary{
					{Number: 1, Title: "One", ColumnName: "Done"},
				},
			},
		},
		[]RoadmapNodeEdge{
			{ID: 99, FromNodeID: 2, ToNodeID: 5},
			{ID: 98, FromNodeID: 1, ToNodeID: 2},
		},
	)
	if doc.Version != 3 || doc.LayoutMode != "manual" {
		t.Fatalf("meta version=%d layout=%q", doc.Version, doc.LayoutMode)
	}
	if len(doc.Nodes) != 3 {
		t.Fatalf("nodes=%d", len(doc.Nodes))
	}
	root := doc.Nodes[0]
	if root.Width != 180 || root.Height != 72 || root.Importance != "medium" {
		t.Fatalf("fixed dims %+v", root)
	}
	if root.ParentID != nil {
		t.Fatalf("root parentId=%v", root.ParentID)
	}
	child := doc.Nodes[1]
	if child.ParentID == nil || *child.ParentID != 1 {
		t.Fatalf("child parent %+v", child.ParentID)
	}
	wantNote := "status: items_done\n#7 PBI-7 (Done)"
	if child.Note != wantNote {
		t.Fatalf("child note=%q", child.Note)
	}
	ver := doc.Nodes[2]
	if ver.Note != "status: verified\n#1 One (Done)\nverifiedAt: 2026-11-30T06:00:00Z" {
		t.Fatalf("verified note=%q", ver.Note)
	}
	if len(doc.Relations) != 2 {
		t.Fatalf("relations=%d", len(doc.Relations))
	}
	if doc.Relations[0].FromID != 1 || doc.Relations[0].ToID != 2 || doc.Relations[0].ID != 6 {
		t.Fatalf("rel0 %+v", doc.Relations[0])
	}
	if doc.Relations[1].FromID != 2 || doc.Relations[1].ToID != 5 || doc.Relations[1].ID != 7 {
		t.Fatalf("rel1 %+v", doc.Relations[1])
	}
	if doc.Relations[0].Kind != "dependency" || !doc.Relations[0].Directed {
		t.Fatalf("rel flags %+v", doc.Relations[0])
	}

	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var untyped map[string]json.RawMessage
	if err := json.Unmarshal(raw, &untyped); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "layoutMode", "nodes", "relations"} {
		if _, ok := untyped[key]; !ok {
			t.Fatalf("missing key %s", key)
		}
	}
	var nodeArr []map[string]any
	_ = json.Unmarshal(untyped["nodes"], &nodeArr)
	if _, ok := nodeArr[0]["parentId"]; !ok {
		t.Fatal("parentId key missing on root")
	}
	if nodeArr[0]["parentId"] != nil {
		t.Fatalf("root parentId=%v", nodeArr[0]["parentId"])
	}
}

func TestBuildDrawMyMapDocumentEmpty(t *testing.T) {
	doc := BuildDrawMyMapDocument(nil, nil)
	if doc.Version != 3 {
		t.Fatal(doc.Version)
	}
	if len(doc.Nodes) != 0 || len(doc.Relations) != 0 {
		t.Fatalf("non-empty %+v", doc)
	}
}