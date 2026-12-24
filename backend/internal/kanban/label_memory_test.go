package kanban

import (
	"context"
	"slices"
)

// Memory labels live on the cards themselves (Item.Labels), so every read path carries them.

func (m *memoryRepo) ListLabels(ctx context.Context, projectID int64) ([]Label, error) {
	if !m.usableProject(ctx, projectID) {
		return []Label{}, nil
	}
	return m.projectLabels(projectID), nil
}

func (m *memoryRepo) ListUsableLabels(ctx context.Context) ([]Label, error) {
	return slices.DeleteFunc(cloneLabels(m.labels), func(l Label) bool { return !m.usableProject(ctx, l.ProjectID) }), nil
}

func (m *memoryRepo) projectLabels(projectID int64) []Label {
	return slices.DeleteFunc(cloneLabels(m.labels), func(l Label) bool { return l.ProjectID != projectID })
}

func (m *memoryRepo) usableLabelIndex(ctx context.Context, id int64) int {
	return slices.IndexFunc(m.labels, func(l Label) bool { return l.ID == id && m.usableProject(ctx, l.ProjectID) })
}

func (m *memoryRepo) labelKeyTaken(projectID int64, key string, exceptID int64) bool {
	return slices.ContainsFunc(m.projectLabels(projectID), func(l Label) bool { return l.ID != exceptID && LabelNameKey(l.Name) == key })
}

func (m *memoryRepo) CreateLabel(ctx context.Context, projectID int64, in LabelInput) (Label, error) {
	if !m.usableProject(ctx, projectID) {
		return Label{}, ErrProject
	}
	if len(m.projectLabels(projectID)) >= MaxProjectLabels {
		return Label{}, ErrLabelLimit
	}
	if m.labelKeyTaken(projectID, LabelNameKey(in.Name), 0) {
		return Label{}, ErrLabelDuplicate
	}
	if m.nextLabelID == 0 {
		m.nextLabelID = 1
	}
	l := Label{ID: m.nextLabelID, ProjectID: projectID, Name: in.Name, Color: in.Color}
	m.nextLabelID++
	m.labels = append(m.labels, l)
	return l, nil
}

func (m *memoryRepo) UpdateLabel(ctx context.Context, id int64, p LabelPatch) (Label, error) {
	idx := m.usableLabelIndex(ctx, id)
	if idx < 0 {
		return Label{}, ErrNotFound
	}
	l := m.labels[idx]
	if p.Name != nil {
		if m.labelKeyTaken(l.ProjectID, LabelNameKey(*p.Name), id) {
			return Label{}, ErrLabelDuplicate
		}
		l.Name = *p.Name
	}
	if p.Color != nil {
		l.Color = *p.Color
	}
	m.labels[idx] = l
	for cid, c := range m.cards {
		for i := range c.Labels {
			if c.Labels[i].ID == id {
				c.Labels = cloneLabels(c.Labels)
				c.Labels[i] = l
				m.cards[cid] = c
				break
			}
		}
	}
	return l, nil
}

func (m *memoryRepo) DeleteLabel(ctx context.Context, id int64) error {
	idx := m.usableLabelIndex(ctx, id)
	if idx < 0 {
		return ErrNotFound
	}
	m.labels = slices.Delete(m.labels, idx, idx+1)
	for cid, c := range m.cards {
		kept := make([]Label, 0, len(c.Labels))
		for _, l := range c.Labels {
			if l.ID != id {
				kept = append(kept, l)
			}
		}
		c.Labels = kept
		m.cards[cid] = c
	}
	return nil
}

// resolveLabels maps ids to labels of the project (id ASC, duplicates dropped); any other id is ErrUnknownLabel.
func (m *memoryRepo) resolveLabels(projectID int64, ids []int64) ([]Label, error) {
	out := []Label{}
	for _, id := range dedupeInt64s(ids) {
		idx := slices.IndexFunc(m.labels, func(l Label) bool { return l.ID == id && l.ProjectID == projectID })
		if idx < 0 {
			return nil, ErrUnknownLabel
		}
		out = append(out, m.labels[idx])
	}
	slices.SortFunc(out, func(a, b Label) int { return int(a.ID - b.ID) })
	return out, nil
}

// moveLabels is moveItemLabelsTx for the memory repository.
func (m *memoryRepo) moveLabels(ctx context.Context, attached []Label, projectID int64) ([]Label, error) {
	ids, missing, err := planLabelMove(attached, m.projectLabels(projectID))
	if err != nil {
		return nil, err
	}
	for _, in := range missing {
		created, err := m.CreateLabel(ctx, projectID, in)
		if err != nil {
			return nil, err
		}
		ids = append(ids, created.ID)
	}
	return m.resolveLabels(projectID, ids)
}

func itemHasAllLabels(it Item, keys []string) bool {
	for _, key := range keys {
		if !slices.ContainsFunc(it.Labels, func(l Label) bool { return LabelNameKey(l.Name) == key }) {
			return false
		}
	}
	return true
}
