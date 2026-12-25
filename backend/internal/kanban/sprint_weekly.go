package kanban

import (
	"context"
	"database/sql"
	"fmt"
)

func (r MySQLRepository) createWeeklySprint(ctx context.Context, in SprintCreateInput) (Sprint, error) {
	name, err := normalizeSprintName(in.Name)
	if err != nil {
		return Sprint{}, err
	}
	goal, err := normalizeSprintGoal(in.Goal)
	if err != nil {
		return Sprint{}, err
	}
	base, err := parseSprintDate(in.StartDate)
	if err != nil {
		return Sprint{}, err
	}
	if in.ProjectID <= 0 {
		return Sprint{}, ErrProject
	}
	instanceStart, err := sprintWeeklyFirstStart(base)
	if err != nil {
		return Sprint{}, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Sprint{}, err
	}
	defer tx.Rollback()
	var locked int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id=? FOR UPDATE`, in.ProjectID).Scan(&locked); err != nil {
		return Sprint{}, dbError(err)
	}
	ruleID, err := upsertSprintWeeklyRule(ctx, tx, in.ProjectID, name, goal)
	if err != nil {
		return Sprint{}, err
	}
	var existingID int64
	err = tx.QueryRowContext(ctx, `
SELECT id FROM sprints WHERE weekly_rule_id=? AND start_date=? LIMIT 1`,
		ruleID, instanceStart).Scan(&existingID)
	if err != nil && err != sql.ErrNoRows {
		return Sprint{}, err
	}
	if err == sql.ErrNoRows {
		res, err := tx.ExecContext(ctx, `
INSERT INTO sprints(project_id, name, goal, start_date, end_date, status, velocity, weekly_rule_id)
VALUES(?,?,?,?,NULL,?,NULL,?)`,
			in.ProjectID, name, goal, instanceStart, SprintStatusPlanned, ruleID)
		if err != nil {
			return Sprint{}, dbError(err)
		}
		existingID, err = res.LastInsertId()
		if err != nil {
			return Sprint{}, err
		}
	}
	out, err := loadSprintFull(ctx, tx, existingID)
	if err != nil {
		return Sprint{}, err
	}
	return out, tx.Commit()
}

func upsertSprintWeeklyRule(ctx context.Context, tx *sql.Tx, projectID int64, name, goal string) (int64, error) {
	var ruleID int64
	err := tx.QueryRowContext(ctx, `
SELECT id FROM sprint_weekly_rules WHERE project_id=? FOR UPDATE`,
		projectID).Scan(&ruleID)
	if err == sql.ErrNoRows {
		res, ierr := tx.ExecContext(ctx, `
INSERT INTO sprint_weekly_rules(project_id, name, goal, enabled)
VALUES(?,?,?,1)`, projectID, name, goal)
		if ierr != nil {
			return 0, dbError(ierr)
		}
		return res.LastInsertId()
	}
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `
UPDATE sprint_weekly_rules SET name=?, goal=?, enabled=1 WHERE id=?`, name, goal, ruleID); err != nil {
		return 0, err
	}
	return ruleID, nil
}

func scanSprintWeeklyRule(row scanner) (SprintWeeklyRule, error) {
	var rule SprintWeeklyRule
	var enabled int
	err := row.Scan(&rule.ID, &rule.ProjectID, &rule.Name, &rule.Goal, &enabled, &rule.CreatedAt, &rule.UpdatedAt)
	if err != nil {
		return SprintWeeklyRule{}, dbError(err)
	}
	rule.Enabled = enabled == 1
	return rule, nil
}

func (r MySQLRepository) ListSprintWeeklyRules(ctx context.Context, projectID int64) ([]SprintWeeklyRule, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT id, project_id, name, goal, enabled, created_at, updated_at
FROM sprint_weekly_rules WHERE project_id=?`,
		projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SprintWeeklyRule{}
	for rows.Next() {
		rule, err := scanSprintWeeklyRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	return out, rows.Err()
}

func (r MySQLRepository) DisableSprintWeeklyRule(ctx context.Context, projectID, ruleID int64) (SprintWeeklyRule, error) {
	res, err := r.DB.ExecContext(ctx, `
UPDATE sprint_weekly_rules SET enabled=0 WHERE id=? AND project_id=?`,
		ruleID, projectID)
	if err != nil {
		return SprintWeeklyRule{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return SprintWeeklyRule{}, err
	}
	if n == 0 {
		return SprintWeeklyRule{}, ErrNotFound
	}
	row := r.DB.QueryRowContext(ctx, `
SELECT id, project_id, name, goal, enabled, created_at, updated_at
FROM sprint_weekly_rules WHERE id=?`, ruleID)
	return scanSprintWeeklyRule(row)
}

func (r MySQLRepository) RunWeeklySprints(ctx context.Context) (int, error) {
	now := sprintWeeklyNow()
	if !sprintIsTokyoSunday(now) {
		return 0, nil
	}
	today := tokyoDay(now)
	rows, err := r.DB.QueryContext(ctx, `
SELECT id, project_id, name, goal FROM sprint_weekly_rules WHERE enabled=1 AND project_id NOT IN (`+trialProjectsSQL+`)`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type ruleRow struct {
		id, projectID int64
		name, goal    string
	}
	var rules []ruleRow
	for rows.Next() {
		var rr ruleRow
		if err = rows.Scan(&rr.id, &rr.projectID, &rr.name, &rr.goal); err != nil {
			return 0, err
		}
		rules = append(rules, rr)
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	created := 0
	for _, rule := range rules {
		var existing int64
		err = r.DB.QueryRowContext(ctx, `
SELECT id FROM sprints WHERE weekly_rule_id=? AND start_date=? LIMIT 1`,
			rule.id, today).Scan(&existing)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return created, err
		}
		_, err = r.DB.ExecContext(ctx, `
INSERT INTO sprints(project_id, name, goal, start_date, end_date, status, velocity, weekly_rule_id)
VALUES(?,?,?,?,NULL,?,NULL,?)`,
			rule.projectID, rule.name, rule.goal, today, SprintStatusPlanned, rule.id)
		if err != nil {
			if isDuplicateKey(err) {
				continue // concurrent run-weekly won the race
			}
			return created, fmt.Errorf("run-weekly insert: %w", dbError(err))
		}
		created++
	}
	return created, nil
}