package kanban

import (
	"context"
	"slices"
	"sort"
	"time"
)

func (m *memoryRepo) ListCodeLineRecords(_ context.Context, projectID int64) ([]CodeLineRecord, error) {
	out := []CodeLineRecord{}
	for _, rec := range m.codeLineRecords {
		if rec.ProjectID == projectID {
			rec.CreatedByName = m.coverageUserName(rec.CreatedByUserID)
			out = append(out, rec)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	if len(out) > codeLineListLimit {
		out = out[:codeLineListLimit]
	}
	return out, nil
}

func (m *memoryRepo) CreateCodeLineRecord(_ context.Context, projectID, userID int64, in PreparedCodeLineInput) (CodeLineRecord, error) {
	if projectID <= 0 || !m.validProject(projectID) ||
		!slices.ContainsFunc(m.users, func(u User) bool { return u.ID == userID }) {
		return CodeLineRecord{}, ErrNotFound
	}
	if m.codeLineRecords == nil {
		m.codeLineRecords = map[int64]CodeLineRecord{}
	}
	m.nextCodeLineID++
	rec := CodeLineRecord{
		ID: m.nextCodeLineID, ProjectID: projectID, ProductLines: in.ProductLines, TestLines: in.TestLines,
		Branch: in.Branch, CommitSha: in.CommitSha, Note: in.Note,
		CreatedByUserID: userID, CreatedAt: time.Now().UTC(),
	}
	m.codeLineRecords[rec.ID] = rec
	rec.CreatedByName = m.coverageUserName(userID)
	return rec, nil
}

func (m *memoryRepo) DeleteCodeLineRecord(_ context.Context, projectID, id int64) error {
	rec, ok := m.codeLineRecords[id]
	if !ok || rec.ProjectID != projectID {
		return ErrNotFound
	}
	delete(m.codeLineRecords, id)
	return nil
}
