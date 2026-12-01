package kanban

import (
	"context"
	"fmt"
	"strings"
)

const sprintsDDL = `CREATE TABLE IF NOT EXISTS sprints (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(120) NOT NULL,
 goal TEXT NOT NULL,
 start_date DATE NOT NULL,
 end_date DATE NULL,
 status VARCHAR(16) NOT NULL,
 velocity INT NULL,
 weekly_rule_id BIGINT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_sprints_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE RESTRICT,
 CONSTRAINT fk_sprints_weekly_rule FOREIGN KEY (weekly_rule_id) REFERENCES sprint_weekly_rules(id) ON DELETE SET NULL,
 INDEX sprints_project_status (project_id, status),
 INDEX sprints_project_start (project_id, start_date DESC, id DESC),
 UNIQUE KEY sprints_weekly_rule_start (weekly_rule_id, start_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const sprintItemsDDL = `CREATE TABLE IF NOT EXISTS sprint_items (
 sprint_id BIGINT NOT NULL,
 item_id BIGINT NOT NULL,
 position INT NOT NULL,
 PRIMARY KEY (sprint_id, item_id),
 CONSTRAINT fk_sprint_items_sprint FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE CASCADE,
 CONSTRAINT fk_sprint_items_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 INDEX sprint_items_item (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const sprintWeeklyRulesDDL = `CREATE TABLE IF NOT EXISTS sprint_weekly_rules (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(120) NOT NULL,
 goal TEXT NOT NULL,
 enabled TINYINT(1) NOT NULL DEFAULT 1,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_sprint_weekly_rules_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE RESTRICT,
 UNIQUE KEY uq_sprint_weekly_rules_project (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeSprints creates sprints / sprint_items if missing (additive; L-456 / L-791).
func (r MySQLRepository) InitializeSprints(ctx context.Context) error {
	var locked int
	if err := r.DB.QueryRowContext(ctx, "SELECT GET_LOCK('scrumboard_sprints_migrate', 30)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return fmt.Errorf("sprints migrate lock busy")
	}
	defer r.DB.ExecContext(ctx, "SELECT RELEASE_LOCK('scrumboard_sprints_migrate')")
	if _, err := r.DB.ExecContext(ctx, sprintWeeklyRulesDDL); err != nil {
		return fmt.Errorf("create sprint_weekly_rules: %w", err)
	}
	if _, err := r.DB.ExecContext(ctx, sprintsDDL); err != nil {
		return fmt.Errorf("create sprints: %w", err)
	}
	if err := r.migrateSprintsEndDateNull(ctx); err != nil {
		return err
	}
	if err := r.migrateSprintsWeeklyRuleID(ctx); err != nil {
		return err
	}
	if _, err := r.DB.ExecContext(ctx, sprintItemsDDL); err != nil {
		return fmt.Errorf("create sprint_items: %w", err)
	}
	return nil
}

func (r MySQLRepository) migrateSprintsEndDateNull(ctx context.Context) error {
	exists, err := r.tableExists(ctx, "sprints")
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	var nullable string
	err = r.DB.QueryRowContext(ctx, `
SELECT IS_NULLABLE FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'sprints' AND COLUMN_NAME = 'end_date'`).Scan(&nullable)
	if err != nil {
		return fmt.Errorf("sprints end_date nullability: %w", err)
	}
	if nullable == "YES" {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, `ALTER TABLE sprints MODIFY end_date DATE NULL`); err != nil {
		return fmt.Errorf("sprints end_date null: %w", err)
	}
	return nil
}

func (r MySQLRepository) migrateSprintsWeeklyRuleID(ctx context.Context) error {
	ok, err := r.columnExists(ctx, "sprints", "weekly_rule_id")
	if err != nil {
		return fmt.Errorf("check sprints.weekly_rule_id: %w", err)
	}
	if ok {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, `ALTER TABLE sprints ADD COLUMN weekly_rule_id BIGINT NULL`); err != nil {
		return fmt.Errorf("add sprints.weekly_rule_id: %w", err)
	}
	// FK added on greenfield DDL; existing DB may add column before sprint_weekly_rules exists (ordering above).
	if _, err = r.DB.ExecContext(ctx, `
ALTER TABLE sprints ADD CONSTRAINT fk_sprints_weekly_rule
 FOREIGN KEY (weekly_rule_id) REFERENCES sprint_weekly_rules(id) ON DELETE SET NULL`); err != nil {
		// duplicate constraint name on re-run — ignore if already there
		if !mysqlErrDuplicate(ctx, err) {
			return fmt.Errorf("sprints weekly_rule_id fk: %w", err)
		}
	}
	if err = r.ensureSprintsWeeklyRuleStartUnique(ctx); err != nil {
		return err
	}
	return nil
}

func (r MySQLRepository) ensureSprintsWeeklyRuleStartUnique(ctx context.Context) error {
	// Prefer UNIQUE for run-weekly idempotency under concurrent schedulers.
	if _, err := r.DB.ExecContext(ctx, `
CREATE UNIQUE INDEX sprints_weekly_rule_start ON sprints (weekly_rule_id, start_date)`); err == nil {
		return nil
	} else if mysqlErrDuplicate(ctx, err) {
		return nil
	}
	// Non-unique index from an earlier migrate: drop then recreate as UNIQUE.
	_, _ = r.DB.ExecContext(ctx, `DROP INDEX sprints_weekly_rule_start ON sprints`)
	if _, err := r.DB.ExecContext(ctx, `
CREATE UNIQUE INDEX sprints_weekly_rule_start ON sprints (weekly_rule_id, start_date)`); err != nil {
		if !mysqlErrDuplicate(ctx, err) {
			return fmt.Errorf("sprints weekly_rule_start unique: %w", err)
		}
	}
	return nil
}

// mysqlErrDuplicate reports duplicate index / constraint (idempotent migrate).
func mysqlErrDuplicate(_ context.Context, err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate key name") ||
		strings.Contains(msg, "Duplicate foreign key constraint") ||
		strings.Contains(msg, "already exists")
}