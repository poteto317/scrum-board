package kanban

import (
	"context"
	"fmt"
	"strconv"
)

// InitializeBoardSettings creates board_settings when missing and ensures card_layout=pack
// and mobile_board_column_id (when columns exist) are seeded. These two are only the start values that
// InitializeColumnProjects copies to every project once: since then the settings of a project are in
// project_board_settings, and a change here has no effect.
func (r MySQLRepository) InitializeBoardSettings(ctx context.Context) error {
	_, err := r.DB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS board_settings (
 setting_key VARCHAR(64) PRIMARY KEY,
 setting_value VARCHAR(255) NOT NULL
) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci`)
	if err != nil {
		return fmt.Errorf("create board_settings: %w", err)
	}
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO board_settings(setting_key, setting_value)
SELECT ?, ?
 WHERE NOT EXISTS (
  SELECT 1 FROM board_settings WHERE setting_key=?
)`, settingKeyCardLayout, CardLayoutPack, settingKeyCardLayout)
	if err != nil {
		return fmt.Errorf("seed board_settings.card_layout: %w", err)
	}
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO board_settings(setting_key, setting_value)
SELECT ?, ?
 WHERE NOT EXISTS (
  SELECT 1 FROM board_settings WHERE setting_key=?
)`, settingKeyPasswordMaxAgeDays, strconv.Itoa(DefaultPasswordMaxAgeDays), settingKeyPasswordMaxAgeDays)
	if err != nil {
		return fmt.Errorf("seed board_settings.password_max_age_days: %w", err)
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	columns, err := listOrderedColumns(ctx, tx)
	if err != nil {
		return err
	}
	if err = seedMobileBoardColumnID(ctx, tx, columns); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return seedActiveProjectID(ctx, r.DB)
}

// runOnce executes query unless marker is in board_settings already. The marker commits together
// with the rows, so a start that stops halfway does it again.
func (r MySQLRepository) runOnce(ctx context.Context, marker, query string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO board_settings(setting_key, setting_value) VALUES(?, '1')`, marker)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, query); err != nil {
		return err
	}
	return tx.Commit()
}
