package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

func (r MySQLRepository) GetWeeklyReport(ctx context.Context, userID int64, weekStart time.Time) (WeeklyReport, error) {
	ws := weekStart.Format("2006-01-02")
	var raw []byte
	var updatedAt time.Time
	err := r.DB.QueryRowContext(ctx, `SELECT fields, updated_at FROM weekly_reports WHERE user_id=? AND week_start=?`, userID, ws).Scan(&raw, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return WeeklyReport{WeekStart: ws, Fields: emptyWeeklyReportFields()}, nil
	}
	if err != nil {
		return WeeklyReport{}, err
	}
	fields, ok := parseWeeklyReportFieldsJSON(raw)
	if !ok {
		return WeeklyReport{WeekStart: ws, Fields: emptyWeeklyReportFields()}, nil
	}
	return WeeklyReport{WeekStart: ws, Fields: fields, UpdatedAt: updatedAt.UTC()}, nil
}

func (r MySQLRepository) PutWeeklyReport(ctx context.Context, userID int64, weekStart time.Time, fields WeeklyReportFields) (WeeklyReport, error) {
	ws := weekStart.Format("2006-01-02")
	payload, err := json.Marshal(fields)
	if err != nil {
		return WeeklyReport{}, err
	}
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO weekly_reports (user_id, week_start, fields)
VALUES (?,?,CAST(? AS JSON))
ON DUPLICATE KEY UPDATE fields=VALUES(fields), updated_at=CURRENT_TIMESTAMP(6)`, userID, ws, string(payload))
	if err != nil {
		return WeeklyReport{}, err
	}
	return r.GetWeeklyReport(ctx, userID, weekStart)
}

func parseWeeklyReportFieldsJSON(raw []byte) (WeeklyReportFields, bool) {
	if len(raw) == 0 {
		return emptyWeeklyReportFields(), true
	}
	var fields WeeklyReportFields
	if err := json.Unmarshal(raw, &fields); err != nil {
		return WeeklyReportFields{}, false
	}
	out, ok := normalizeWeeklyReportFields(fields)
	if !ok {
		return WeeklyReportFields{}, false
	}
	return out, true
}

type weeklyReportCandidate struct {
	doneAt time.Time
	number int64
	title  string
}

func (r MySQLRepository) ListWeeklyReportSuggestions(ctx context.Context, user User, weekStart time.Time) ([]WeeklyReportSuggestion, error) {
	weekEnd := weeklyReportWeekEnd(weekStart)
	items, err := r.ListLivingItems(ctx)
	if err != nil {
		return nil, err
	}
	_, cols, err := r.columnsWithKnownIDs(ctx)
	if err != nil {
		return nil, err
	}
	colName := map[int64]string{}
	for _, c := range cols {
		colName[c.ID] = c.Name
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	aclMap, err := r.ListACLEntriesForItems(ctx, ids)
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