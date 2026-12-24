package kanban

import (
	"context"
	"time"
)

func (m *memoryRepo) ListArchivedItems(ctx context.Context, projectID int64, limit int, before int64) ([]Item, int64, error) {
	if projectID <= 0 || !m.usableProject(ctx, projectID) {
		return nil, 0, ErrProject
	}
	if limit < 1 {
		limit = defaultArchiveListLimit
	}
	out := []Item{}
	for _, c := range m.cards {
		if !m.living(c) || c.ArchivedAt == nil || m.cardProjectID(c) != projectID {
			continue
		}
		out = append(out, listShaped(c))
	}
	// newest archived first
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			ai, aj := out[i].ArchivedAt, out[j].ArchivedAt
			if aj.After(*ai) || (aj.Equal(*ai) && out[j].ID > out[i].ID) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if before > 0 {
		var pivot *Item
		for i := range out {
			if out[i].ID == before {
				pivot = &out[i]
				break
			}
		}
		if pivot == nil || pivot.ArchivedAt == nil {
			return nil, 0, errArchiveListBefore
		}
		filtered := out[:0]
		for _, it := range out {
			if it.ArchivedAt.Before(*pivot.ArchivedAt) || (it.ArchivedAt.Equal(*pivot.ArchivedAt) && it.ID < pivot.ID) {
				filtered = append(filtered, it)
			}
		}
		out = filtered
	}
	nextBefore := int64(0)
	if len(out) > limit {
		out = out[:limit]
		nextBefore = out[len(out)-1].ID
	}
	return out, nextBefore, nil
}

func (m *memoryRepo) ArchiveDoneItems(_ context.Context) (int, error) {
	now := time.Now().UTC()
	cutoff := now.Add(-archiveAfterDone)
	var due []int64
	for _, c := range m.cards {
		if !m.living(c) || c.ArchivedAt != nil || !m.finishedColumn(c.ColumnID) {
			continue
		}
		if c.DoneAt == nil || c.DoneAt.After(cutoff) {
			continue
		}
		due = append(due, c.ID)
	}
	// Stable order by id for batching.
	for i := 0; i < len(due); i++ {
		for j := i + 1; j < len(due); j++ {
			if due[j] < due[i] {
				due[i], due[j] = due[j], due[i]
			}
		}
	}
	archived := 0
	for start := 0; start < len(due); start += archiveBatchSize {
		end := start + archiveBatchSize
		if end > len(due) {
			end = len(due)
		}
		for _, id := range due[start:end] {
			c, ok := m.cards[id]
			if !ok || !m.living(c) || c.ArchivedAt != nil {
				continue
			}
			ts := now
			c.ArchivedAt = &ts
			m.cards[id] = c
			archived++
		}
	}
	return archived, nil
}

func (m *memoryRepo) RestoreArchivedItem(_ context.Context, id, projectID int64) (Item, error) {
	c, ok := m.cards[id]
	if !ok || !m.living(c) || c.ArchivedAt == nil || m.cardProjectID(c) != projectID {
		return Item{}, ErrNotFound
	}
	now := time.Now().UTC()
	c.ArchivedAt = nil
	c.DoneAt = &now
	if !m.finishedColumn(c.ColumnID) {
		c.ColumnID = 3
	}
	c.Position = m.nextPosition(c.ColumnID, projectID)
	c.UpdatedAt = now
	m.cards[id] = c
	_ = m.ClearRoadmapVerifiedIfNeededForItems(context.Background(), []int64{id})
	return c, nil
}

// finishedColumn reports whether the column is Done or Close (see isFinishedColumnName).
func (m *memoryRepo) finishedColumn(id int64) bool {
	for _, col := range m.columns {
		if col.ID == id {
			return isFinishedColumnName(col.Name)
		}
	}
	return false
}

var _ ArchiveRepository = (*memoryRepo)(nil)
