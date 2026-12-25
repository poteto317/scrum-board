package kanban

import (
	"context"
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
	items, err := m.listAllNotDeleted(ctx)
	if err != nil {
		return nil, err
	}
	colName := map[int64]string{}
	for _, c := range m.columns {
		colName[c.ID] = c.Name
	}
	finishedInWeek := make([]Item, 0, len(items))
	for _, it := range items {
		if !isWeeklyReportFinishedColumn(colName[it.ColumnID]) {
			continue
		}
		if !itemDoneInWeek(it, weekStart, weekEnd) {
			continue
		}
		finishedInWeek = append(finishedInWeek, it)
	}
	return buildWeeklyReportSuggestions(ctx, m, user, weekStart, weekEnd, finishedInWeek)
}

// listAllNotDeleted collects every item outside the trash, archived ones included.
func (m *memoryRepo) listAllNotDeleted(_ context.Context) ([]Item, error) {
	if m.listLivingFail != nil {
		return nil, m.listLivingFail
	}
	var all []Item
	for _, c := range m.cards {
		if m.living(c) {
			all = append(all, c)
		}
	}
	return all, nil
}
