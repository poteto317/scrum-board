package kanban

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const projectAIProposalKindConstraint = "chk_project_ai_proposal_kind"

// migrateProjectAIProposals adds columns and rebuilds the kind CHECK on an older table
// (idempotent; same connection as initializeProjectAIChat).
func migrateProjectAIProposals(ctx context.Context, conn *sql.Conn) error {
	columns := []struct {
		name, exists, add string
	}{
		{"project_ai_proposals.recurring_name",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'recurring_name'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN recurring_name VARCHAR(80) NULL AFTER base_description`},
		{"project_ai_proposals.recurring_cron",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'recurring_cron'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN recurring_cron VARCHAR(64) NULL AFTER recurring_name`},
		{"project_ai_proposals.recurring_timezone",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'recurring_timezone'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN recurring_timezone VARCHAR(64) NULL AFTER recurring_cron`},
		{"project_ai_proposals.recurring_rule_id",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'recurring_rule_id'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN recurring_rule_id BIGINT NULL AFTER created_item_number`},
		{"project_ai_proposals.created_recurring_rule_id",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'created_recurring_rule_id'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN created_recurring_rule_id BIGINT NULL AFTER recurring_rule_id`},
		{"project_ai_proposals.target_enabled",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'target_enabled'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN target_enabled TINYINT(1) NULL AFTER created_recurring_rule_id`},
		{"project_ai_proposals.base_enabled",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'base_enabled'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN base_enabled TINYINT(1) NULL AFTER target_enabled`},
		{"project_ai_proposals.source_image_ids",
			`SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = 'source_image_ids'`,
			`ALTER TABLE project_ai_proposals ADD COLUMN source_image_ids JSON NULL AFTER base_enabled`},
	}
	for _, col := range columns {
		var count int
		if err := conn.QueryRowContext(ctx, col.exists).Scan(&count); err != nil {
			return fmt.Errorf("check %s: %w", col.name, err)
		}
		if count > 0 {
			continue
		}
		if _, err := conn.ExecContext(ctx, col.add); err != nil {
			return fmt.Errorf("add %s: %w", col.name, err)
		}
	}
	return migrateProjectAIProposalKindCheck(ctx, conn)
}

func migrateProjectAIProposalKindCheck(ctx context.Context, conn *sql.Conn) error {
	var clause sql.NullString
	err := conn.QueryRowContext(ctx, `
SELECT cc.CHECK_CLAUSE
  FROM information_schema.TABLE_CONSTRAINTS tc
  JOIN information_schema.CHECK_CONSTRAINTS cc
    ON cc.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA
   AND cc.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
 WHERE tc.TABLE_SCHEMA = DATABASE() AND tc.TABLE_NAME = 'project_ai_proposals'
   AND tc.CONSTRAINT_TYPE = 'CHECK' AND tc.CONSTRAINT_NAME = ?`, projectAIProposalKindConstraint).Scan(&clause)
	if err == sql.ErrNoRows {
		if _, err = conn.ExecContext(ctx, `ALTER TABLE project_ai_proposals ADD CONSTRAINT `+projectAIProposalKindConstraint+
			` CHECK (`+projectAIProposalKindCheck+`)`); err != nil {
			return fmt.Errorf("add %s: %w", projectAIProposalKindConstraint, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", projectAIProposalKindConstraint, err)
	}
	if clause.Valid && strings.Contains(strings.ToLower(clause.String), ProposalKindColumnCreate) {
		return nil
	}
	if _, err = conn.ExecContext(ctx, `ALTER TABLE project_ai_proposals DROP CHECK `+projectAIProposalKindConstraint); err != nil {
		return fmt.Errorf("drop %s: %w", projectAIProposalKindConstraint, err)
	}
	if _, err = conn.ExecContext(ctx, `ALTER TABLE project_ai_proposals ADD CONSTRAINT `+projectAIProposalKindConstraint+
		` CHECK (`+projectAIProposalKindCheck+`)`); err != nil {
		return fmt.Errorf("add %s: %w", projectAIProposalKindConstraint, err)
	}
	return nil
}