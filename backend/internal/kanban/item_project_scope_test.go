package kanban

import "testing"

func TestScopedRelatedItems(t *testing.T) {
	links := []RelatedItem{{Kind: relatedKindItem, ProjectID: 2}, {Kind: relatedKindItem, ProjectID: 1}, {Kind: "url"}}
	if relatedWithinScope(1, links) || !relatedWithinScope(1, links[1:]) || !relatedWithinScope(0, links) {
		t.Fatal("incorrect peer scope")
	}
}
