package kanban

import (
	"context"
	"slices"
	"sort"
	"time"
)

func (m *memoryRepo) ensureCoverage() {
	if m.coverageRecords == nil {
		m.coverageRecords = map[int64]CoverageRecord{}
	}
	if m.nextCoverageID == 0 {
		m.nextCoverageID = 1
	}
}

func (m *memoryRepo) coverageUserName(userID int64) string {
	for _, u := range m.users {
		if u.ID == userID {
			return u.DisplayName
		}
	}
	return ""
}

// withCreatorName resolves the creator's name at read time, like the JOIN of the MySQL store.
func (m *memoryRepo) withCreatorName(rec CoverageRecord) CoverageRecord {
	rec.CreatedByName = m.coverageUserName(rec.CreatedByUserID)
	return rec
}

func coverageListView(rec CoverageRecord) CoverageRecord {
	out := rec
	out.PackageCount = len(rec.Packages)
	out.Packages = []CoveragePackage{}
	return out
}

func (m *memoryRepo) ListCoverageRecords(_ context.Context, projectID int64) ([]CoverageRecord, error) {
	m.ensureCoverage()
	out := []CoverageRecord{}
	for _, rec := range m.coverageRecords {
		if rec.ProjectID == projectID {
			out = append(out, coverageListView(m.withCreatorName(rec)))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	if len(out) > coverageListLimit {
		out = out[:coverageListLimit]
	}
	return out, nil
}

func (m *memoryRepo) GetCoverageRecord(_ context.Context, projectID, id int64) (CoverageRecord, error) {
	m.ensureCoverage()
	rec, ok := m.coverageRecords[id]
	if !ok || rec.ProjectID != projectID {
		return CoverageRecord{}, ErrNotFound
	}
	out := m.withCreatorName(rec)
	if out.Packages == nil {
		out.Packages = []CoveragePackage{}
	}
	out.PackageCount = len(out.Packages)
	return out, nil
}

func (m *memoryRepo) CreateCoverageRecord(_ context.Context, projectID, userID int64, in PreparedCoverageInput) (CoverageRecord, error) {
	m.ensureCoverage()
	if projectID <= 0 || !m.validProject(projectID) {
		return CoverageRecord{}, ErrNotFound
	}
	if !slices.ContainsFunc(m.users, func(u User) bool { return u.ID == userID }) {
		return CoverageRecord{}, ErrNotFound
	}
	now := time.Now().UTC()
	id := m.nextCoverageID
	m.nextCoverageID++
	packages := in.Packages
	if packages == nil {
		packages = []CoveragePackage{}
	}
	rec := CoverageRecord{
		ID: id, ProjectID: projectID, Percent: in.Percent, Branch: in.Branch,
		CommitSha: in.CommitSha, Note: in.Note, Packages: packages, PackageCount: len(packages),
		CreatedByUserID: userID, CreatedByName: m.coverageUserName(userID), CreatedAt: now,
	}
	m.coverageRecords[id] = rec
	return rec, nil
}

func (m *memoryRepo) DeleteCoverageRecord(_ context.Context, projectID, id int64) error {
	m.ensureCoverage()
	rec, ok := m.coverageRecords[id]
	if !ok || rec.ProjectID != projectID {
		return ErrNotFound
	}
	delete(m.coverageRecords, id)
	return nil
}
