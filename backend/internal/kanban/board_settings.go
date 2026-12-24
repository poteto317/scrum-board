package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

const (
	settingKeyCardLayout          = "card_layout"
	settingKeyMobileBoardColumnID = "mobile_board_column_id"
	settingKeyActiveProjectID     = "active_project_id"
	settingKeyPasswordMaxAgeDays  = "password_max_age_days"
)

func normalizeCardLayout(v string) string {
	if v == CardLayoutFree {
		return CardLayoutFree
	}
	return CardLayoutPack
}

func fallbackMobileColumnID(columns []Column) int64 {
	for _, c := range columns {
		if c.Name == "Todo" {
			return c.ID
		}
	}
	if len(columns) == 0 {
		return 0
	}
	best := columns[0]
	for _, c := range columns[1:] {
		if c.Position < best.Position || (c.Position == best.Position && c.ID < best.ID) {
			best = c
		}
	}
	return best.ID
}

func resolveMobileBoardColumnID(saved int64, columns []Column) int64 {
	if saved > 0 {
		for _, c := range columns {
			if c.ID == saved {
				return saved
			}
		}
	}
	return fallbackMobileColumnID(columns)
}

func columnIDExists(columns []Column, id int64) bool {
	for _, c := range columns {
		if c.ID == id {
			return true
		}
	}
	return false
}

// BoardSettingsPatch is the PATCH body (pointers = omitted).
type BoardSettingsPatch struct {
	CardLayout          *string `json:"cardLayout"`
	MobileBoardColumnID *int64  `json:"mobileBoardColumnId"`
	ActiveProjectID     *int64  `json:"activeProjectId"`
	PasswordMaxAgeDays  *int    `json:"passwordMaxAgeDays"`
}

// applyBoardSettingsPatch merges a partial patch onto current (raw) settings.
// At least one key is required. columns are those of the project the patch is about. activeProjectId must be a positive id
// that exists in projects. Omitted keys stay at their raw values (L-841).
func applyBoardSettingsPatch(current BoardSettings, columns []Column, projects []Project, in BoardSettingsPatch) (BoardSettings, error) {
	if in.CardLayout == nil && in.MobileBoardColumnID == nil && in.ActiveProjectID == nil && in.PasswordMaxAgeDays == nil {
		return BoardSettings{}, ErrBoardSettings
	}
	next := current
	if in.CardLayout != nil {
		if *in.CardLayout != CardLayoutPack && *in.CardLayout != CardLayoutFree {
			return BoardSettings{}, ErrBoardSettings
		}
		next.CardLayout = *in.CardLayout
	}
	if in.MobileBoardColumnID != nil {
		id := *in.MobileBoardColumnID
		if id <= 0 || !columnIDExists(columns, id) {
			return BoardSettings{}, ErrBoardSettings
		}
		next.MobileBoardColumnID = id
	}
	if in.ActiveProjectID != nil {
		id := *in.ActiveProjectID
		if id <= 0 || !projectIDExists(projects, id) {
			return BoardSettings{}, ErrBoardSettings
		}
		next.ActiveProjectID = id
	}
	if in.PasswordMaxAgeDays != nil {
		if *in.PasswordMaxAgeDays < 0 {
			return BoardSettings{}, ErrBoardSettings
		}
		next.PasswordMaxAgeDays = *in.PasswordMaxAgeDays
	}
	return next, nil
}

// loadBoardSettings reads the shared values only: ActiveProjectID is not the choice of the caller, and
// the layout and the mobile column are empty (projectBoardSettings has them).
// Use loadUserBoardSettings wherever the project in use matters.
func loadBoardSettings(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (BoardSettings, error) {
	settings := BoardSettings{PasswordMaxAgeDays: DefaultPasswordMaxAgeDays}
	var active string
	err := q.QueryRowContext(ctx, "SELECT setting_value FROM board_settings WHERE setting_key=?", settingKeyActiveProjectID).Scan(&active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return BoardSettings{}, err
	}
	if err == nil {
		if id, parseErr := strconv.ParseInt(active, 10, 64); parseErr == nil {
			settings.ActiveProjectID = id
		}
	}
	var maxAge string
	err = q.QueryRowContext(ctx, "SELECT setting_value FROM board_settings WHERE setting_key=?", settingKeyPasswordMaxAgeDays).Scan(&maxAge)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return BoardSettings{}, err
	}
	if err == nil {
		if days, parseErr := strconv.Atoi(maxAge); parseErr == nil && days >= 0 {
			settings.PasswordMaxAgeDays = days
		}
	}
	return settings, nil
}

func upsertBoardSetting(ctx context.Context, tx *sql.Tx, key, value string) error {
	_, err := tx.ExecContext(ctx, `
INSERT INTO board_settings(setting_key, setting_value) VALUES(?, ?)
ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, key, value)
	return err
}

// projectBoardSettings reads the layout and the mobile column of a project. mobileColumnID is 0 when
// none was chosen; it may name a column that is gone (resolveMobileBoardColumnID).
func projectBoardSettings(ctx context.Context, q settingsQuery, projectID int64) (layout string, mobileColumnID int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT card_layout, COALESCE(mobile_board_column_id, 0) FROM project_board_settings WHERE project_id=?`, projectID).
		Scan(&layout, &mobileColumnID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", 0, fmt.Errorf("read board settings of project %d: %w", projectID, err)
	}
	return normalizeCardLayout(layout), mobileColumnID, nil
}

func saveProjectBoardSettings(ctx context.Context, tx *sql.Tx, projectID int64, layout string, mobileColumnID int64) error {
	_, err := tx.ExecContext(ctx, `
INSERT INTO project_board_settings(project_id, card_layout, mobile_board_column_id) VALUES(?, ?, NULLIF(?, 0))
ON DUPLICATE KEY UPDATE card_layout=VALUES(card_layout), mobile_board_column_id=VALUES(mobile_board_column_id)`, projectID, layout, mobileColumnID)
	return err
}

// patchTarget is the project whose layout and mobile column a patch is about: requested, or the one
// that is active after the patch. A caller without any project has none to change; what is not about
// a project can still be patched, and the target is 0 then. An unusable ActiveProjectID is left to
// applyBoardSettingsPatch, which names it in the error.
func patchTarget(requested int64, patch BoardSettingsPatch, active int64, projects []Project) (int64, error) {
	if requested > 0 {
		if !projectIDExists(projects, requested) {
			return 0, ErrProject
		}
		return requested, nil
	}
	if patch.ActiveProjectID != nil {
		return *patch.ActiveProjectID, nil
	}
	target := resolveActiveProjectID(active, projects)
	if target == 0 && patch.changesProject() {
		return 0, ErrProject
	}
	return target, nil
}

// changesProject reports whether the patch has settings that belong to a project.
func (p BoardSettingsPatch) changesProject() bool {
	return p.CardLayout != nil || p.MobileBoardColumnID != nil
}

func (r MySQLRepository) PatchBoardSettings(ctx context.Context, patch BoardSettingsPatch, projectID int64) (BoardSettings, []Item, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	defer tx.Rollback()

	allColumns, err := lockColumnRows(ctx, tx)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	projects, err := listProjects(ctx, tx)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	current, err := loadUserBoardSettings(ctx, tx)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	target, err := patchTarget(projectID, patch, current.ActiveProjectID, projects)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	columns := columnsOf(allColumns, target)
	if current.CardLayout, current.MobileBoardColumnID, err = projectBoardSettings(ctx, tx, target); err != nil {
		return BoardSettings{}, nil, err
	}
	next, err := applyBoardSettingsPatch(current, columns, projects, patch)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	if patch.changesProject() {
		// The new row locks the project row of target, and saving the choice locks the one of another
		// project. Lock all of them in id order first, as CreateProject and ReorderProjects do, to avoid
		// a deadlock.
		if err = lockProjectRowsForShare(ctx, tx); err != nil {
			return BoardSettings{}, nil, err
		}
		if err = saveProjectBoardSettings(ctx, tx, target, next.CardLayout, next.MobileBoardColumnID); err != nil {
			return BoardSettings{}, nil, err
		}
	}
	if patch.ActiveProjectID != nil {
		if err = saveActiveProject(ctx, tx, next.ActiveProjectID); err != nil {
			return BoardSettings{}, nil, err
		}
	}
	if patch.PasswordMaxAgeDays != nil {
		if err = upsertBoardSetting(ctx, tx, settingKeyPasswordMaxAgeDays, strconv.Itoa(next.PasswordMaxAgeDays)); err != nil {
			return BoardSettings{}, nil, err
		}
	}
	settings := BoardSettings{
		CardLayout:          next.CardLayout,
		MobileBoardColumnID: resolveMobileBoardColumnID(next.MobileBoardColumnID, columns),
		ActiveProjectID:     resolveActiveProjectID(next.ActiveProjectID, projects),
		PasswordMaxAgeDays:  next.PasswordMaxAgeDays,
	}
	var cards []Item
	if current.CardLayout == CardLayoutFree && next.CardLayout == CardLayoutPack {
		if cards, err = packCards(ctx, tx, target, columns); err != nil {
			return BoardSettings{}, nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return BoardSettings{}, nil, err
	}
	return settings, cards, nil
}

// packCards numbers the cards of a project in the order they were placed freely, and lists them.
func packCards(ctx context.Context, tx *sql.Tx, projectID int64, columns projectColumns) ([]Item, error) {
	if err := reassignPositionsByOffsetY(ctx, tx, columns); err != nil {
		return nil, err
	}
	return listOrderedCards(ctx, tx, projectID)
}

// UpdateBoardSettings writes a full settings snapshot for the active project (integration / legacy). MobileBoardColumnID==0 keeps the mobile row.
func (r MySQLRepository) UpdateBoardSettings(ctx context.Context, in BoardSettings) (BoardSettings, []Item, error) {
	patch := BoardSettingsPatch{CardLayout: &in.CardLayout}
	if in.MobileBoardColumnID > 0 {
		id := in.MobileBoardColumnID
		patch.MobileBoardColumnID = &id
	}
	if in.ActiveProjectID > 0 {
		id := in.ActiveProjectID
		patch.ActiveProjectID = &id
	}
	return r.PatchBoardSettings(ctx, patch, 0)
}

func seedMobileBoardColumnID(ctx context.Context, tx *sql.Tx, columns []Column) error {
	if len(columns) == 0 {
		return nil
	}
	id := fallbackMobileColumnID(columns)
	if id <= 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO board_settings(setting_key, setting_value)
SELECT ?, ?
 WHERE NOT EXISTS (
  SELECT 1 FROM board_settings WHERE setting_key=?
)`, settingKeyMobileBoardColumnID, strconv.FormatInt(id, 10), settingKeyMobileBoardColumnID)
	if err != nil {
		return fmt.Errorf("seed board_settings.mobile_board_column_id: %w", err)
	}
	return nil
}

// seedActiveProjectID inserts the first project's id when the row is missing.
// An existing row, including an invalid id, is left unchanged (L-841).
func seedActiveProjectID(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM board_settings WHERE setting_key=?`, settingKeyActiveProjectID).Scan(&n); err != nil {
		return fmt.Errorf("check board_settings.active_project_id: %w", err)
	}
	if n > 0 {
		return nil
	}
	var id int64
	err := db.QueryRowContext(ctx, `SELECT id FROM projects ORDER BY position, id LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("seed board_settings.active_project_id: %w", err)
	}
	_, err = db.ExecContext(ctx, `
INSERT INTO board_settings(setting_key, setting_value)
SELECT ?, ?
 WHERE NOT EXISTS (
  SELECT 1 FROM board_settings WHERE setting_key=?
)`, settingKeyActiveProjectID, strconv.FormatInt(id, 10), settingKeyActiveProjectID)
	if err != nil {
		return fmt.Errorf("seed board_settings.active_project_id: %w", err)
	}
	return nil
}
