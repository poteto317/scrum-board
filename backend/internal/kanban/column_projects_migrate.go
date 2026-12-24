package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// Keep in sync with database/init/001_schema.sql (project_board_settings).
const projectBoardSettingsDDL = `CREATE TABLE IF NOT EXISTS project_board_settings (
 project_id BIGINT NOT NULL PRIMARY KEY,
 card_layout VARCHAR(16) NOT NULL DEFAULT 'pack',
 mobile_board_column_id BIGINT NULL,
 CONSTRAINT fk_project_board_settings_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const columnProjectsMigrateLock = "scrumboard_column_projects_migrate"

// boardSettingsSplitMarker is the key in board_settings that tells that the shared layout and
// mobile column were copied to every project.
const boardSettingsSplitMarker = "board_settings_split"

// InitializeColumnProjects gives every column to one project: a column that several projects used
// becomes one column in each of them, and whatever pointed at it follows. It must run after
// InitializeColumnScopes, InitializeUserViewSettings and InitializeProjectAIChat.
//
// It runs at every start. An older version that was still serving may have added columns or
// projects since the last one, and each step only touches what is not right yet.
func (r MySQLRepository) InitializeColumnProjects(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("column projects connection: %w", err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, columnProjectsMigrateLock, migrateLockWaitSeconds)
	if err != nil {
		return fmt.Errorf("column projects migrate lock: %w", err)
	}
	defer release()
	if _, err := r.DB.ExecContext(ctx, projectBoardSettingsDDL); err != nil {
		return fmt.Errorf("create project_board_settings: %w", err)
	}
	if err := r.swapColumnNameKey(ctx); err != nil {
		return err
	}
	if err := r.splitColumns(ctx); err != nil {
		return fmt.Errorf("split columns: %w", err)
	}
	return r.requireColumnProject(ctx)
}

// swapColumnNameKey lets two projects have a column of the same name.
func (r MySQLRepository) swapColumnNameKey(ctx context.Context) error {
	if err := r.addIndexIfMissing(ctx, "board_columns", "uq_board_columns_project_name",
		`ALTER TABLE board_columns ADD UNIQUE KEY uq_board_columns_project_name (project_id, name)`); err != nil {
		return err
	}
	old, err := r.indexExists(ctx, "board_columns", "unique_column_name")
	if err != nil || !old {
		return err
	}
	if _, err := r.DB.ExecContext(ctx, `ALTER TABLE board_columns DROP INDEX unique_column_name`); err != nil {
		return fmt.Errorf("drop unique_column_name: %w", err)
	}
	return nil
}

// requireColumnProject closes the way for columns without a project. It fails, and the next start
// tries again, when an older version added one after splitColumns.
func (r MySQLRepository) requireColumnProject(ctx context.Context) error {
	done, err := r.foreignKeyExists(ctx, "board_columns", "fk_board_columns_project")
	if err != nil || done {
		return err
	}
	if _, err := r.DB.ExecContext(ctx, `ALTER TABLE board_columns
 MODIFY COLUMN project_id BIGINT NOT NULL,
 ADD CONSTRAINT fk_board_columns_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE`); err != nil {
		return fmt.Errorf("require board_columns.project_id: %w", err)
	}
	return nil
}

// sharedColumn is a column as the migration finds it. projectID is 0 while no project owns it.
type sharedColumn struct {
	id, projectID int64
	name          string
	position      int
	scope         []int64
}

// columnHomes are the projects that get the column, by id: those it was shown in (an empty scope is
// every project) and those that use it anyway. A column nobody has goes to the first project of the
// list, so that it is not lost. projects is in display order.
func columnHomes(scope, usedBy, projects []int64) []int64 {
	homes := []int64{}
	for _, id := range projects {
		if len(scope) == 0 || slices.Contains(scope, id) || slices.Contains(usedBy, id) {
			homes = append(homes, id)
		}
	}
	if len(homes) == 0 && len(projects) > 0 {
		homes = append(homes, projects[0])
	}
	slices.Sort(homes)
	return homes
}

func (r MySQLRepository) splitColumns(ctx context.Context) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The same lock as every writer of columns and items, of the older version too.
	columns, err := lockSharedColumns(ctx, tx)
	if err != nil {
		return err
	}
	projects, err := queryIDs(ctx, tx, `SELECT id FROM projects ORDER BY position, id`)
	if err != nil {
		return err
	}
	for i := range columns {
		if !slices.Contains(projects, columns[i].projectID) {
			columns[i].projectID = 0
		}
	}
	if err := giveColumnsToProjects(ctx, tx, columns, projects); err != nil {
		return err
	}
	for _, id := range projects {
		if err := ensureDefaultColumns(ctx, tx, id); err != nil {
			return err
		}
	}
	for _, t := range []struct {
		name string
		add  bool
	}{
		{"items", true},
		{"recurring_rules", true},
		{"project_ai_proposals", false}, // a column that the project never had must not appear for a proposal
	} {
		if err := followColumns(ctx, tx, t.name, t.add); err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
	}
	if err := followFilterColumns(ctx, tx, columns); err != nil {
		return fmt.Errorf("user_list_filters: %w", err)
	}
	if err := splitBoardSettings(ctx, tx, columns, projects); err != nil {
		return fmt.Errorf("board settings: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM board_columns
 WHERE project_id IS NULL OR project_id NOT IN (SELECT id FROM projects)`); err != nil {
		return err
	}
	// An older version still reads project_ids.
	if _, err := tx.ExecContext(ctx, `UPDATE board_columns SET project_ids=JSON_ARRAY(project_id)
 WHERE project_ids IS NULL OR project_ids<>JSON_ARRAY(project_id)`); err != nil {
		return err
	}
	return tx.Commit()
}

func lockSharedColumns(ctx context.Context, tx *sql.Tx) ([]sharedColumn, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name, position, project_ids, COALESCE(project_id, 0)
 FROM board_columns ORDER BY id FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []sharedColumn{}
	for rows.Next() {
		var c sharedColumn
		var scope []byte
		if err := rows.Scan(&c.id, &c.name, &c.position, &scope, &c.projectID); err != nil {
			return nil, err
		}
		if scope != nil {
			if err := json.Unmarshal(scope, &c.scope); err != nil {
				return nil, fmt.Errorf("project_ids of column %d: %w", c.id, err)
			}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// queryIDs returns the ids of a query that selects only them.
func queryIDs(ctx context.Context, q dbQuerier, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// giveColumnsToProjects keeps the row for the first home and adds a row for each of the others.
func giveColumnsToProjects(ctx context.Context, tx *sql.Tx, columns []sharedColumn, projects []int64) error {
	for _, c := range columns {
		if c.projectID != 0 {
			continue
		}
		// Proposals of the AI do not count: narrowing a scope never looked at them, so they may name a
		// column that was hidden from their project on purpose.
		usedBy, err := queryIDs(ctx, tx, `SELECT project_id FROM items WHERE column_id=?
 UNION SELECT project_id FROM recurring_rules WHERE column_id=?`, c.id, c.id)
		if err != nil {
			return err
		}
		for i, home := range columnHomes(c.scope, usedBy, projects) {
			if i == 0 {
				_, taken, err := columnIDByName(ctx, tx, home, c.name)
				if err != nil {
					return err
				}
				if !taken {
					if _, err := tx.ExecContext(ctx, `UPDATE board_columns SET project_id=? WHERE id=?`, home, c.id); err != nil {
						return err
					}
				}
				continue
			}
			if _, err := ensureColumn(ctx, tx, home, c.name, c.position); err != nil {
				return err
			}
		}
	}
	return nil
}

// columnIDByName compares names as the unique key does.
func columnIDByName(ctx context.Context, tx *sql.Tx, projectID int64, name string) (id int64, ok bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM board_columns WHERE project_id=? AND name=?`, projectID, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

func ensureColumn(ctx context.Context, tx *sql.Tx, projectID int64, name string, position int) (int64, error) {
	id, ok, err := columnIDByName(ctx, tx, projectID, name)
	if err != nil || ok {
		return id, err
	}
	return insertColumn(ctx, tx, projectID, name, position)
}

// ensureDefaultColumns completes a project without Todo: items start there. The project was made by
// an older version, which did not give it columns.
func ensureDefaultColumns(ctx context.Context, tx *sql.Tx, projectID int64) error {
	_, ok, err := columnIDByName(ctx, tx, projectID, todoColumnName)
	if err != nil || ok {
		return err
	}
	var next int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position)+1, 0) FROM board_columns WHERE project_id=?`, projectID).Scan(&next); err != nil {
		return err
	}
	for i, name := range defaultColumnNames {
		if _, err := ensureColumn(ctx, tx, projectID, name, next+i); err != nil {
			return err
		}
	}
	return nil
}

// followColumns points the rows of table at the column of the same name in their own project. add
// makes the column when the project has none; without it the rows get NULL.
func followColumns(ctx context.Context, tx *sql.Tx, table string, add bool) error {
	type stray struct {
		projectID, columnID int64
		name                string
		position            int
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT t.project_id, t.column_id, c.name, c.position
 FROM `+table+` t JOIN board_columns c ON c.id=t.column_id JOIN projects p ON p.id=t.project_id
 WHERE NOT (c.project_id <=> t.project_id) ORDER BY t.project_id, t.column_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	strays := []stray{}
	for rows.Next() {
		var s stray
		if err := rows.Scan(&s.projectID, &s.columnID, &s.name, &s.position); err != nil {
			return err
		}
		strays = append(strays, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, s := range strays {
		var target any
		if !add {
			id, ok, err := columnIDByName(ctx, tx, s.projectID, s.name)
			if err != nil {
				return err
			}
			if ok {
				target = id
			}
		} else if target, err = ensureColumn(ctx, tx, s.projectID, s.name, s.position); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET column_id=?, updated_at=updated_at WHERE project_id=? AND column_id=?`,
			target, s.projectID, s.columnID); err != nil {
			return err
		}
	}
	return nil
}

// followFilterColumns does the same for the statuses chosen in the list filters. before are the
// columns as they were: a chosen id may be one of a row that is about to go.
func followFilterColumns(ctx context.Context, tx *sql.Tx, before []sharedColumn) error {
	names := make(map[int64]string, len(before))
	for _, c := range before {
		names[c.id] = c.name
	}
	type filter struct {
		userID, projectID int64
		board, backlog    []byte
	}
	rows, err := tx.QueryContext(ctx, `SELECT user_id, project_id, board_status_ids, backlog_status_ids
 FROM user_list_filters ORDER BY user_id, project_id FOR UPDATE`)
	if err != nil {
		return err
	}
	defer rows.Close()
	filters := []filter{}
	for rows.Next() {
		var f filter
		if err := rows.Scan(&f.userID, &f.projectID, &f.board, &f.backlog); err != nil {
			return err
		}
		filters = append(filters, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for _, f := range filters {
		board, boardChanged, err := followStatusIDs(ctx, tx, f.projectID, f.board, names)
		if err != nil {
			return err
		}
		backlog, backlogChanged, err := followStatusIDs(ctx, tx, f.projectID, f.backlog, names)
		if err != nil {
			return err
		}
		if !boardChanged && !backlogChanged {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE user_list_filters SET board_status_ids=?, backlog_status_ids=?
 WHERE user_id=? AND project_id=?`, string(board), string(backlog), f.userID, f.projectID); err != nil {
			return err
		}
	}
	return nil
}

// followStatusIDs leaves a value that is not a list of ids alone: readers take it as "no filter".
func followStatusIDs(ctx context.Context, tx *sql.Tx, projectID int64, raw []byte, names map[int64]string) (out []byte, changed bool, err error) {
	ids, ok := parseStoredIDArray(raw)
	if !ok {
		return raw, false, nil
	}
	next := make([]int64, 0, len(ids))
	for _, id := range ids {
		name, ok := names[id]
		if !ok {
			// Added by this run, or gone long ago. Readers drop an id that is not there.
			next = append(next, id)
			continue
		}
		own, ok, err := columnIDByName(ctx, tx, projectID, name)
		if err != nil {
			return nil, false, err
		}
		if ok && !slices.Contains(next, own) {
			next = append(next, own)
		}
	}
	if slices.Equal(ids, next) {
		return raw, false, nil
	}
	out, err = json.Marshal(next)
	return out, true, err
}

// splitBoardSettings copies the shared layout and mobile column to every project, once.
func splitBoardSettings(ctx context.Context, tx *sql.Tx, before []sharedColumn, projects []int64) error {
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO board_settings(setting_key, setting_value) VALUES(?, '1')`, boardSettingsSplitMarker)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	shared, err := sharedSettingValues(ctx, tx)
	if err != nil {
		return err
	}
	mobileID, _ := strconv.ParseInt(shared[settingKeyMobileBoardColumnID], 10, 64) // 0 when missing
	i := slices.IndexFunc(before, func(c sharedColumn) bool { return c.id == mobileID })
	for _, projectID := range projects {
		var mobile any
		if i >= 0 {
			id, ok, err := columnIDByName(ctx, tx, projectID, before[i].name)
			if err != nil {
				return err
			}
			if ok {
				mobile = id
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO project_board_settings(project_id, card_layout, mobile_board_column_id) VALUES(?,?,?)`,
			projectID, normalizeCardLayout(shared[settingKeyCardLayout]), mobile); err != nil {
			return err
		}
	}
	return nil
}

func sharedSettingValues(ctx context.Context, tx *sql.Tx) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT setting_key, setting_value FROM board_settings WHERE setting_key IN (?, ?)`,
		settingKeyCardLayout, settingKeyMobileBoardColumnID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, rows.Err()
}
