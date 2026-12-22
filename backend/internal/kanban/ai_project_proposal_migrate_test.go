package kanban

import (
	"context"
	"strings"
	"testing"
)

const legacyProjectAIProposalsDDL = `CREATE TABLE project_ai_proposals (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  message_id BIGINT NOT NULL,
  project_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL,
  kind VARCHAR(32) NOT NULL,
  item_number BIGINT NULL,
  item_title VARCHAR(200) NULL,
  column_id BIGINT NULL,
  column_name VARCHAR(60) NULL,
  title VARCHAR(200) NULL,
  description TEXT NULL,
  base_description TEXT NULL,
  state VARCHAR(16) NOT NULL DEFAULT 'pending',
  created_item_number BIGINT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  CONSTRAINT fk_project_ai_proposal_message FOREIGN KEY (message_id) REFERENCES project_ai_messages(id) ON DELETE CASCADE,
  CONSTRAINT chk_project_ai_proposal_kind CHECK (kind IN ('status_change', 'description_edit', 'item_create')),
  CONSTRAINT chk_project_ai_proposal_state CHECK (state IN ('pending', 'applied', 'dismissed')),
  INDEX project_ai_proposals_message (message_id, id),
  INDEX project_ai_proposals_scope (project_id, user_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

func TestMigrateProjectAIProposalsIdempotent(t *testing.T) {
	db := mysqlTestDB(t, "")
	// Compare both CHECK expressions in MySQL's canonical form.
	const kindQuery = `
SELECT cc.CHECK_CLAUSE FROM information_schema.TABLE_CONSTRAINTS tc
 JOIN information_schema.CHECK_CONSTRAINTS cc ON cc.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA AND cc.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
 WHERE tc.TABLE_SCHEMA = DATABASE() AND tc.TABLE_NAME = 'project_ai_proposals' AND tc.CONSTRAINT_NAME = 'chk_project_ai_proposal_kind'`
	freshKind := scalar[string](t, db, kindQuery)
	repo := MySQLRepository{DB: db}
	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_proposals`)
	mustExec(t, db, legacyProjectAIProposalsDDL)
	ctx := context.Background()
	if err := repo.InitializeProjectAIChat(ctx); err != nil {
		t.Fatal(err)
	}
	want := projectAIChatShapesOf(t, db).proposals
	if err := repo.InitializeProjectAIChat(ctx); err != nil {
		t.Fatal(err)
	}
	if got := projectAIChatShapesOf(t, db).proposals; got != want {
		t.Fatalf("second migrate changed shape\nwant=%s\ngot=%s", want, got)
	}
	if got := scalar[string](t, db, kindQuery); got != freshKind || got == "" {
		t.Fatalf("kind check=%q want %q", got, freshKind)
	}
	for _, col := range []string{"recurring_name", "recurring_cron", "recurring_timezone", "recurring_rule_id", "created_recurring_rule_id", "target_enabled", "base_enabled", "source_image_ids"} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_proposals' AND COLUMN_NAME = ?`, col).Scan(&count); err != nil || count != 1 {
			t.Fatalf("column %s: count=%d err=%v", col, count, err)
		}
	}
}

// A table migrated before column proposals has the recurring kinds only: the CHECK is rebuilt.
func TestMigrateProjectAIProposalsAllowsColumnCreate(t *testing.T) {
	db := mysqlTestDB(t, "")
	repo := MySQLRepository{DB: db}
	mustExec(t, db, `ALTER TABLE project_ai_proposals DROP CHECK chk_project_ai_proposal_kind`)
	mustExec(t, db, `ALTER TABLE project_ai_proposals ADD CONSTRAINT chk_project_ai_proposal_kind CHECK (kind IN ('status_change', 'description_edit', 'item_create', 'recurring_create', 'recurring_set_enabled', 'recurring_delete'))`)
	if err := repo.InitializeProjectAIChat(context.Background()); err != nil {
		t.Fatal(err)
	}
	clause := scalar[string](t, db, `SELECT CHECK_CLAUSE FROM information_schema.CHECK_CONSTRAINTS WHERE CONSTRAINT_SCHEMA = DATABASE() AND CONSTRAINT_NAME = 'chk_project_ai_proposal_kind'`)
	if !strings.Contains(clause, ProposalKindColumnCreate) {
		t.Fatalf("kind check=%q", clause)
	}
}
