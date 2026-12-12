package kanban

import (
	"context"
)

// enrichRoadmapNodes builds every exported node from a fixed number of reads, whatever the node count:
// the links of all nodes, the CanView columns of every linked item, and the allowlists of those items.
func (h handler) enrichRoadmapNodes(ctx context.Context, records []RoadmapNodeRecord, user *User) ([]RoadmapNode, error) {
	nodeIDs := make([]int64, len(records))
	for i, rec := range records {
		nodeIDs[i] = rec.ID
	}
	var linksByNode map[int64][]RoadmapItemLink
	if len(nodeIDs) > 0 { // no nodes, no read (the repository would return an empty map anyway)
		var err error
		if linksByNode, err = h.repo.ListRoadmapItemLinksForNodes(ctx, nodeIDs); err != nil {
			return nil, err
		}
	}
	itemsByID, aclByID, err := h.loadRoadmapLinkedItems(ctx, linksByNode)
	if err != nil {
		return nil, err
	}
	out := make([]RoadmapNode, 0, len(records))
	for _, rec := range records {
		out = append(out, buildRoadmapNode(rec, linksByNode[rec.ID], itemsByID, aclByID, user))
	}
	return out, nil
}

// loadRoadmapLinkedItems reads the CanView columns and allowlists of every item linked from any node.
// Item ids are de-duplicated and sorted; nothing is read when no node links an item. A failed read fails the export.
func (h handler) loadRoadmapLinkedItems(ctx context.Context, linksByNode map[int64][]RoadmapItemLink) (map[int64]Item, map[int64]ItemACL, error) {
	var itemIDs []int64
	for _, links := range linksByNode {
		for _, l := range links {
			itemIDs = append(itemIDs, l.ItemID)
		}
	}
	if len(itemIDs) == 0 {
		return nil, nil, nil
	}
	return loadItemsWithACL(ctx, h.repo, itemIDs)
}

// buildRoadmapNode turns one node's links into the exported node. It reads nothing: itemsByID holds the columns
// CanView needs for the living items (an id missing from it is not visible to anyone), aclByID the allowlists
// (an id without an entry has no allowlist).
func buildRoadmapNode(rec RoadmapNodeRecord, links []RoadmapItemLink, itemsByID map[int64]Item, aclByID map[int64]ItemACL, user *User) RoadmapNode {
	statusInputs := make([]RoadmapStatusInput, 0, len(links))
	visible := make([]RoadmapNodeItemSummary, 0, len(links))
	for _, l := range links {
		canView := false
		if card, ok := itemsByID[l.ItemID]; ok {
			if acl, ok := aclByID[l.ItemID]; ok {
				card.ACL = &acl
			}
			canView = CanView(aclStateFromItem(card), user)
		}
		statusInputs = append(statusInputs, RoadmapStatusInput{
			HasLink:       true,
			Trashed:       l.Deleted,
			Archived:      l.Archived,
			ColumnName:    l.ColumnName,
			CountsForDone: canView,
		})
		if canView && !l.Deleted && !l.Archived {
			visible = append(visible, RoadmapNodeItemSummary{
				Number:     l.Number,
				Title:      l.Title,
				ColumnName: l.ColumnName,
			})
		}
	}
	status := ComputeRoadmapNodeStatus(statusInputs, rec.VerifiedAt)
	verifiedAt := rec.VerifiedAt
	if status != RoadmapStatusVerified {
		verifiedAt = nil
	}
	return RoadmapNode{
		ID:          rec.ID,
		ProjectID:   rec.ProjectID,
		Title:       rec.Title,
		Description: rec.Description,
		Position:    rec.Position,
		CanvasX:     rec.CanvasX,
		CanvasY:     rec.CanvasY,
		ParentID:    rec.ParentID,
		VerifiedAt:  verifiedAt,
		Status:      status,
		Items:       visible,
		CreatedAt:   rec.CreatedAt,
		UpdatedAt:   rec.UpdatedAt,
	}
}
