package kanban

import "testing"

func TestScopedBoardColumns(t *testing.T) {
	b := Board{Settings: BoardSettings{ActiveProjectID: 2, MobileBoardColumnID: 3}, Columns: []Column{{ID: 1}, {ID: 2, ProjectIDs: []int64{1, 2}}, {ID: 3, ProjectIDs: []int64{2}}}}
	scopeBoardColumns(&b, 1)
	if b.Settings.ActiveProjectID != 1 || b.Settings.MobileBoardColumnID == 3 || len(b.Columns) != 2 || len(b.Columns[1].ProjectIDs) != 1 || b.Columns[1].ProjectIDs[0] != 1 {
		t.Fatalf("%+v", b)
	}
}

func TestScopedRelatedItems(t *testing.T) {
	links := []RelatedItem{{Kind: relatedKindItem, ProjectID: 2}, {Kind: relatedKindItem, ProjectID: 1}, {Kind: "url"}}
	if relatedWithinScope(1, links) || !relatedWithinScope(1, links[1:]) || !relatedWithinScope(0, links) {
		t.Fatal("incorrect peer scope")
	}
}
