package kanban

import (
	"context"
	"sort"
	"time"
)

func (m *memoryRepo) ensurePerf() {
	if m.perfRecords == nil {
		m.perfRecords = map[int64]PerfRecord{}
	}
}

func (m *memoryRepo) ListPerfRecords(_ context.Context, projectID int64) ([]PerfRecord, error) {
	m.ensurePerf()
	out := []PerfRecord{}
	for _, rec := range m.perfRecords {
		if rec.ProjectID != projectID {
			continue
		}
		cp := rec
		applyPerfSampleSummary(&cp)
		cp.Samples = []PerfSample{}
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > perfListLimit {
		out = out[:perfListLimit]
	}
	return out, nil
}

func (m *memoryRepo) GetPerfRecord(_ context.Context, projectID, id int64) (PerfRecord, error) {
	m.ensurePerf()
	rec, ok := m.perfRecords[id]
	if !ok || rec.ProjectID != projectID {
		return PerfRecord{}, ErrNotFound
	}
	cp := rec
	applyPerfSampleSummary(&cp)
	return cp, nil
}

func (m *memoryRepo) CreatePerfRecord(_ context.Context, projectID, userID int64, in PreparedPerfInput) (PerfRecord, error) {
	m.ensurePerf()
	if !projectIDExists(m.projects, projectID) {
		return PerfRecord{}, ErrNotFound
	}
	name := ""
	for _, u := range m.users {
		if u.ID == userID {
			name = u.DisplayName
			break
		}
	}
	m.nextPerfID++
	id := m.nextPerfID
	samples := append([]PerfSample{}, in.Samples...)
	rec := PerfRecord{
		ID: id, ProjectID: projectID, Label: in.Label, Note: in.Note, Source: in.Source,
		Samples: samples, CreatedByUserID: userID, CreatedByName: name, CreatedAt: time.Now().UTC(),
	}
	applyPerfSampleSummary(&rec)
	m.perfRecords[id] = rec
	return rec, nil
}

func (m *memoryRepo) DeletePerfRecord(_ context.Context, projectID, id int64) error {
	m.ensurePerf()
	rec, ok := m.perfRecords[id]
	if !ok || rec.ProjectID != projectID {
		return ErrNotFound
	}
	delete(m.perfRecords, id)
	return nil
}
