package kanban

import (
	"context"
)

func (h handler) enrichRoadmapNodes(ctx context.Context, records []RoadmapNodeRecord, user *User) ([]RoadmapNode, error) {
	out := make([]RoadmapNode, 0, len(records))
	for _, rec := range records {
		node, err := h.enrichRoadmapNode(ctx, rec, user)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}

func (h handler) enrichRoadmapNode(ctx context.Context, rec RoadmapNodeRecord, user *User) (RoadmapNode, error) {
	links, err := h.repo.ListRoadmapItemLinks(ctx, rec.ID)
	if err != nil {
		return RoadmapNode{}, err
	}
	itemIDs := make([]int64, 0, len(links))
	for _, l := range links {
		itemIDs = append(itemIDs, l.ItemID)
	}
	aclByID, err := h.repo.ListACLEntriesForItems(ctx, itemIDs)
	if err != nil {
		return RoadmapNode{}, err
	}
	statusInputs := make([]RoadmapStatusInput, 0, len(links))
	visible := make([]RoadmapNodeItemSummary, 0, len(links))
	for _, l := range links {
		canView := false
		if card, err := h.repo.GetItem(ctx, l.ItemID); err == nil {
			st := aclStateFromItem(card)
			if acl, ok := aclByID[l.ItemID]; ok {
				card.ACL = &acl
				st = aclStateFromItem(card)
			}
			canView = CanView(st, user)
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
	if visible == nil {
		visible = []RoadmapNodeItemSummary{}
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
	}, nil
}
