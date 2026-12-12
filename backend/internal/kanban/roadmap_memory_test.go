package kanban

import (
	"context"
	"slices"
	"time"
)

func (m *memoryRepo) ensureRoadmap() {
	if m.roadmapNodeItems == nil {
		m.roadmapNodeItems = map[int64][]int64{}
	}
	if m.roadmapEdges == nil {
		m.roadmapEdges = []RoadmapNodeEdge{}
	}
}

func roadmapNodeByID(nodes []RoadmapNodeRecord, id int64) RoadmapNodeRecord {
	for _, n := range nodes {
		if n.ID == id {
			return n
		}
	}
	return RoadmapNodeRecord{}
}

func (m *memoryRepo) memoryRoadmapNodeIDs(projectID int64) map[int64]struct{} {
	ids := map[int64]struct{}{}
	for _, n := range m.roadmapNodes {
		if n.ProjectID == projectID {
			ids[n.ID] = struct{}{}
		}
	}
	return ids
}

func (m *memoryRepo) memoryValidateRoadmapParent(projectID, nodeID, parentID int64) error {
	if parentID == nodeID {
		return ErrRoadmapParent
	}
	parent, err := m.GetRoadmapNode(context.Background(), projectID, parentID)
	if err != nil {
		return ErrRoadmapParent
	}
	if parent.ParentID != nil {
		return ErrRoadmapParent
	}
	for _, n := range m.roadmapNodes {
		if n.ProjectID == projectID && n.ParentID != nil && *n.ParentID == nodeID {
			return ErrRoadmapParent
		}
	}
	return nil
}

func (m *memoryRepo) columnName(columnID int64) string {
	for _, c := range m.columns {
		if c.ID == columnID {
			return c.Name
		}
	}
	return ""
}

func (m *memoryRepo) livingForRoadmap(c Item) bool {
	return c.DeletedAt == nil
}

func (m *memoryRepo) roadmapItemLink(itemID int64) (RoadmapItemLink, bool) {
	c, ok := m.cards[itemID]
	if !ok {
		return RoadmapItemLink{}, false
	}
	return RoadmapItemLink{
		ItemID:     itemID,
		Number:     c.Number,
		Title:      c.Title,
		ColumnName: m.columnName(c.ColumnID),
		ProjectID:  m.cardProjectID(c),
		Deleted:    c.DeletedAt != nil,
		Archived:   c.ArchivedAt != nil,
	}, true
}

func (m *memoryRepo) ListRoadmapNodes(_ context.Context, projectID int64) ([]RoadmapNodeRecord, error) {
	if !m.projectExists(projectID) {
		return nil, ErrNotFound
	}
	m.ensureRoadmap()
	out := make([]RoadmapNodeRecord, 0)
	for _, n := range m.roadmapNodes {
		if n.ProjectID == projectID {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b RoadmapNodeRecord) int {
		if c := cmpCompare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmpCompare64(a.ID, b.ID)
	})
	return out, nil
}

func cmpCompare(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func cmpCompare64(a, b int64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func (m *memoryRepo) GetRoadmapNode(_ context.Context, projectID, id int64) (RoadmapNodeRecord, error) {
	m.ensureRoadmap()
	for _, n := range m.roadmapNodes {
		if n.ID == id && n.ProjectID == projectID {
			return n, nil
		}
	}
	return RoadmapNodeRecord{}, ErrNotFound
}

func (m *memoryRepo) CreateRoadmapNode(_ context.Context, projectID int64, in RoadmapNodeInput) (RoadmapNodeRecord, error) {
	if !m.projectExists(projectID) {
		return RoadmapNodeRecord{}, ErrNotFound
	}
	m.ensureRoadmap()
	if m.nextRoadmapNodeID == 0 {
		m.nextRoadmapNodeID = 1
	}
	maxPos := -1
	for _, n := range m.roadmapNodes {
		if n.ProjectID == projectID && n.Position > maxPos {
			maxPos = n.Position
		}
	}
	now := time.Now().UTC()
	rec := RoadmapNodeRecord{
		ID:          m.nextRoadmapNodeID,
		ProjectID:   projectID,
		Title:       in.Title,
		Description: in.Description,
		Position:    maxPos + 1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.nextRoadmapNodeID++
	m.roadmapNodes = append(m.roadmapNodes, rec)
	m.roadmapNodeItems[rec.ID] = []int64{}
	return rec, nil
}

func (m *memoryRepo) UpdateRoadmapNode(_ context.Context, projectID, id int64, p RoadmapNodePatch) (RoadmapNodeRecord, error) {
	m.ensureRoadmap()
	for i, n := range m.roadmapNodes {
		if n.ID != id || n.ProjectID != projectID {
			continue
		}
		if p.Title != nil {
			n.Title = *p.Title
		}
		if p.Description != nil {
			n.Description = *p.Description
		}
		if p.Position != nil {
			n.Position = *p.Position
		}
		if p.CanvasX != nil {
			n.CanvasX = *p.CanvasX
		}
		if p.CanvasY != nil {
			n.CanvasY = *p.CanvasY
		}
		if p.ClearParent {
			n.ParentID = nil
		} else if p.ParentID != nil {
			if err := m.memoryValidateRoadmapParent(projectID, id, *p.ParentID); err != nil {
				return RoadmapNodeRecord{}, err
			}
			pid := *p.ParentID
			n.ParentID = &pid
		}
		n.UpdatedAt = time.Now().UTC()
		m.roadmapNodes[i] = n
		return n, nil
	}
	return RoadmapNodeRecord{}, ErrNotFound
}

func (m *memoryRepo) DeleteRoadmapNode(_ context.Context, projectID, id int64) error {
	m.ensureRoadmap()
	for i, n := range m.roadmapNodes {
		if n.ID == id && n.ProjectID == projectID {
			for j := range m.roadmapNodes {
				if m.roadmapNodes[j].ProjectID == projectID && m.roadmapNodes[j].ParentID != nil && *m.roadmapNodes[j].ParentID == id {
					m.roadmapNodes[j].ParentID = nil
				}
			}
			nextEdges := make([]RoadmapNodeEdge, 0, len(m.roadmapEdges))
			for _, e := range m.roadmapEdges {
				if e.FromNodeID == id || e.ToNodeID == id {
					continue
				}
				nextEdges = append(nextEdges, e)
			}
			m.roadmapEdges = nextEdges
			m.roadmapNodes = append(m.roadmapNodes[:i], m.roadmapNodes[i+1:]...)
			delete(m.roadmapNodeItems, id)
			return nil
		}
	}
	return ErrNotFound
}

func (m *memoryRepo) ListRoadmapEdges(_ context.Context, projectID int64) ([]RoadmapNodeEdge, error) {
	if !m.projectExists(projectID) {
		return nil, ErrNotFound
	}
	m.ensureRoadmap()
	out := make([]RoadmapNodeEdge, 0)
	for _, e := range m.roadmapEdges {
		from := roadmapNodeByID(m.roadmapNodes, e.FromNodeID)
		if from.ProjectID == projectID {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b RoadmapNodeEdge) int {
		return cmpCompare64(a.ID, b.ID)
	})
	return out, nil
}

func (m *memoryRepo) ReplaceRoadmapEdges(ctx context.Context, projectID int64, inputs []RoadmapEdgeInput) ([]RoadmapNodeEdge, error) {
	if !m.projectExists(projectID) {
		return nil, ErrNotFound
	}
	m.ensureRoadmap()
	nodeIDs := m.memoryRoadmapNodeIDs(projectID)
	if err := validateRoadmapEdgeInputs(inputs, nodeIDs); err != nil {
		return nil, err
	}
	next := make([]RoadmapNodeEdge, 0, len(m.roadmapEdges))
	for _, e := range m.roadmapEdges {
		if roadmapNodeByID(m.roadmapNodes, e.FromNodeID).ProjectID != projectID {
			next = append(next, e)
		}
	}
	if m.nextRoadmapEdgeID == 0 {
		m.nextRoadmapEdgeID = 1
	}
	for _, in := range inputs {
		rec := RoadmapNodeEdge{ID: m.nextRoadmapEdgeID, FromNodeID: in.FromNodeID, ToNodeID: in.ToNodeID}
		m.nextRoadmapEdgeID++
		next = append(next, rec)
	}
	m.roadmapEdges = next
	return m.ListRoadmapEdges(ctx, projectID)
}

func (m *memoryRepo) ListRoadmapItemLinks(_ context.Context, nodeID int64) ([]RoadmapItemLink, error) {
	m.ensureRoadmap()
	ids := m.roadmapNodeItems[nodeID]
	links := make([]RoadmapItemLink, 0, len(ids))
	for _, itemID := range ids {
		if l, ok := m.roadmapItemLink(itemID); ok {
			links = append(links, l)
		}
	}
	slices.SortFunc(links, func(a, b RoadmapItemLink) int {
		return cmpCompare64(a.Number, b.Number)
	})
	return links, nil
}

func (m *memoryRepo) ReplaceRoadmapNodeItems(_ context.Context, projectID, nodeID int64, numbers []int64) error {
	if _, err := m.GetRoadmapNode(context.Background(), projectID, nodeID); err != nil {
		return err
	}
	itemIDs, err := m.resolveLivingRoadmapNumbers(projectID, numbers)
	if err != nil {
		return err
	}
	m.ensureRoadmap()
	m.roadmapNodeItems[nodeID] = itemIDs
	m.memoryClearRoadmapVerifiedIfNeeded(nodeID)
	return nil
}

func (m *memoryRepo) resolveLivingRoadmapNumbers(projectID int64, numbers []int64) ([]int64, error) {
	if len(numbers) == 0 {
		return []int64{}, nil
	}
	seen := map[int64]struct{}{}
	ids := make([]int64, 0, len(numbers))
	for _, num := range numbers {
		if num <= 0 {
			return nil, ErrRoadmapItem
		}
		if _, dup := seen[num]; dup {
			return nil, ErrRoadmapItem
		}
		seen[num] = struct{}{}
		var found bool
		for _, c := range m.cards {
			if !m.livingForRoadmap(c) || c.ArchivedAt != nil {
				continue
			}
			if m.cardProjectID(c) == projectID && c.Number == num {
				ids = append(ids, c.ID)
				found = true
				break
			}
		}
		if !found {
			return nil, ErrRoadmapItem
		}
	}
	return ids, nil
}

func (m *memoryRepo) SetRoadmapNodeVerified(_ context.Context, projectID, nodeID int64) (RoadmapNodeRecord, error) {
	if _, err := m.GetRoadmapNode(context.Background(), projectID, nodeID); err != nil {
		return RoadmapNodeRecord{}, err
	}
	links, err := m.ListRoadmapItemLinks(context.Background(), nodeID)
	if err != nil {
		return RoadmapNodeRecord{}, err
	}
	if len(links) == 0 || !objectiveRoadmapLinksDone(links) {
		return RoadmapNodeRecord{}, ErrRoadmapVerify
	}
	now := time.Now().UTC()
	for i, n := range m.roadmapNodes {
		if n.ID == nodeID && n.ProjectID == projectID {
			n.VerifiedAt = &now
			n.UpdatedAt = now
			m.roadmapNodes[i] = n
			return n, nil
		}
	}
	return RoadmapNodeRecord{}, ErrNotFound
}

func (m *memoryRepo) ClearRoadmapNodeVerified(_ context.Context, projectID, nodeID int64) (RoadmapNodeRecord, error) {
	m.ensureRoadmap()
	for i, n := range m.roadmapNodes {
		if n.ID == nodeID && n.ProjectID == projectID {
			n.VerifiedAt = nil
			n.UpdatedAt = time.Now().UTC()
			m.roadmapNodes[i] = n
			return n, nil
		}
	}
	return RoadmapNodeRecord{}, ErrNotFound
}

func (m *memoryRepo) ClearRoadmapVerifiedIfNeededForItems(_ context.Context, itemIDs []int64) error {
	m.ensureRoadmap()
	nodeSet := map[int64]struct{}{}
	for nodeID, links := range m.roadmapNodeItems {
		for _, linkID := range links {
			for _, itemID := range itemIDs {
				if linkID == itemID {
					nodeSet[nodeID] = struct{}{}
				}
			}
		}
	}
	for nodeID := range nodeSet {
		m.memoryClearRoadmapVerifiedIfNeeded(nodeID)
	}
	return nil
}

func (m *memoryRepo) memoryClearRoadmapVerifiedIfNeeded(nodeID int64) {
	m.ensureRoadmap()
	for i, n := range m.roadmapNodes {
		if n.ID != nodeID || n.VerifiedAt == nil {
			continue
		}
		links, _ := m.ListRoadmapItemLinks(context.Background(), nodeID)
		if !objectiveRoadmapLinksDone(links) {
			n.VerifiedAt = nil
			m.roadmapNodes[i] = n
		}
		return
	}
}

func (m *memoryRepo) memoryDeleteRoadmapLinksForItem(itemID int64) {
	m.ensureRoadmap()
	for nodeID, links := range m.roadmapNodeItems {
		next := links[:0]
		for _, id := range links {
			if id != itemID {
				next = append(next, id)
			}
		}
		if len(next) != len(links) {
			m.roadmapNodeItems[nodeID] = next
			m.memoryClearRoadmapVerifiedIfNeeded(nodeID)
		}
	}
}

func (m *memoryRepo) memoryRoadmapOnColumnChange(itemID int64) {
	_ = m.ClearRoadmapVerifiedIfNeededForItems(context.Background(), []int64{itemID})
}

func (m *memoryRepo) ListRoadmapItemLinksForNodes(ctx context.Context, nodeIDs []int64) (map[int64][]RoadmapItemLink, error) {
	out := make(map[int64][]RoadmapItemLink)
	for _, id := range sortedUniqueIDs(nodeIDs) {
		links, err := m.ListRoadmapItemLinks(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(links) > 0 {
			out[id] = links
		}
	}
	return out, nil
}

// ListItemACLByIDs mirrors the MySQL method: deleted items are left out, archived ones are returned.
func (m *memoryRepo) ListItemACLByIDs(_ context.Context, ids []int64) (map[int64]Item, error) {
	out := make(map[int64]Item, len(ids))
	for _, id := range ids {
		if c, ok := m.cards[id]; ok && c.DeletedAt == nil {
			// Like the MySQL read: only the CanView columns, with an empty access reading as open.
			c.ACL = nil
			if c.ViewAccess == "" {
				c.ViewAccess = ViewAccessOpen
			}
			if c.EditAccess == "" {
				c.EditAccess = EditAccessOpen
			}
			out[id] = c
		}
	}
	return out, nil
}
