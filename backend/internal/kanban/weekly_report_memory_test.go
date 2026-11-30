package kanban

import (
	"context"
	"slices"
	"time"
)

type weeklyReportKey struct {
	userID    int64
	weekStart string
}

type memoryWeeklyReport struct {
	fields    WeeklyReportFields
	updatedAt time.Time
}

func (m *memoryRepo) GetWeeklyReport(_ context.Context, userID int64, weekStart time.Time) (WeeklyReport, error) {
	if m.weeklyReports == nil {
		return WeeklyReport{WeekStart: weekStart.Format("2006-01-02"), Fields: emptyWeeklyReportFields()}, nil
	}
	key := weeklyReportKey{userID: userID, weekStart: weekStart.Format("2006-01-02")}
	if row, ok := m.weeklyReports[key]; ok {
		return WeeklyReport{WeekStart: key.weekStart, Fields: row.fields, UpdatedAt: row.updatedAt}, nil
	}
	return WeeklyReport{WeekStart: key.weekStart, Fields: emptyWeeklyReportFields()}, nil
}

func (m *memoryRepo) PutWeeklyReport(_ context.Context, userID int64, weekStart time.Time, fields WeeklyReportFields) (WeeklyReport, error) {
	if m.weeklyReports == nil {
		m.weeklyReports = map[weeklyReportKey]memoryWeeklyReport{}
	}
	ws := weekStart.Format("2006-01-02")
	key := weeklyReportKey{userID: userID, weekStart: ws}
	now := time.Now().UTC()
	m.weeklyReports[key] = memoryWeeklyReport{fields: fields, updatedAt: now}
	return WeeklyReport{WeekStart: ws, Fields: fields, UpdatedAt: now}, nil
}

func (m *memoryRepo) ListWeeklyReportSuggestions(ctx context.Context, user User, weekStart time.Time) ([]WeeklyReportSuggestion, error) {
	weekEnd := weeklyReportWeekEnd(weekStart)
	items, err := m.ListLivingItems(ctx)
	if err != nil {
		return nil, err
	}
	colName := map[int64]string{}
	for _, c := range m.columns {
		colName[c.ID] = c.Name
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	aclMap, err := m.ListACLEntriesForItems(ctx, ids)
	if err != nil {
		return nil, err
	}
	var candidates []weeklyReportCandidate
	for _, it := range items {
		if !isWeeklyReportFinishedColumn(colName[it.ColumnID]) {
			continue
		}
		if !itemDoneInWeek(it, weekStart, weekEnd) {
			continue
		}
		if !itemTouchedByUser(it, user, weekStart, weekEnd) {
			continue
		}
		state := ItemACLState{
			ViewAccess:      it.ViewAccess,
			EditAccess:      it.EditAccess,
			CreatedByUserID: it.CreatedByUserID,
		}
		if acl, ok := aclMap[it.ID]; ok {
			state.ViewUserIDs = acl.ViewUserIDs
			state.EditUserIDs = acl.EditUserIDs
		}
		if !CanView(state, &user) {
			continue
		}
		if it.DoneAt == nil {
			continue
		}
		candidates = append(candidates, weeklyReportCandidate{
			doneAt: it.DoneAt.UTC(),
			number: it.Number,
			title:  it.Title,
		})
	}
	slices.SortFunc(candidates, func(a, b weeklyReportCandidate) int {
		if c := b.doneAt.Compare(a.doneAt); c != 0 {
			return c
		}
		if a.number < b.number {
			return 1
		}
		if a.number > b.number {
			return -1
		}
		return 0
	})
	out := make([]WeeklyReportSuggestion, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, WeeklyReportSuggestion{Number: c.number, Title: c.title})
		if len(out) >= weeklyReportSuggestionsMax {
			break
		}
	}
	return out, nil
}