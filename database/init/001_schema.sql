SET NAMES utf8mb4;
CREATE TABLE projects (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 name VARCHAR(80) NOT NULL,
 position INT NOT NULL DEFAULT 0,
 roadmap_view VARCHAR(16) NOT NULL DEFAULT 'members',
 roadmap_edit VARCHAR(16) NOT NULL DEFAULT 'members',
 draw_my_map_embed_url TEXT NULL,
 repository_url TEXT NULL,
 platforms VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 created_by_user_id BIGINT NULL
) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
INSERT INTO projects(id, name, position) VALUES (1, 'メイン', 0);
CREATE TABLE board_columns (
 project_ids JSON NULL,
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(60) NOT NULL,
 position INT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 UNIQUE KEY uq_board_columns_project_name (project_id, name),
 CONSTRAINT fk_board_columns_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/column_projects_migrate.go (projectBoardSettingsDDL).
CREATE TABLE IF NOT EXISTS project_board_settings (
 project_id BIGINT NOT NULL PRIMARY KEY,
 card_layout VARCHAR(16) NOT NULL DEFAULT 'pack',
 mobile_board_column_id BIGINT NULL,
 CONSTRAINT fk_project_board_settings_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE items (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 column_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 title VARCHAR(200) NOT NULL,
 description TEXT NOT NULL,
 solution TEXT NOT NULL DEFAULT (''),
 position INT NOT NULL DEFAULT 0,
 offset_y INT NOT NULL DEFAULT 0,
 backlog_position INT NOT NULL DEFAULT 0,
 assignee VARCHAR(60) NOT NULL DEFAULT '',
 close_reason TEXT NOT NULL DEFAULT (''),
 favorite TINYINT(1) NOT NULL DEFAULT 0,
 due_at DATETIME NULL,
 done_at DATETIME(6) NULL,
 archived_at DATETIME(6) NULL,
 deleted_at DATETIME(6) NULL,
 view_access VARCHAR(16) NOT NULL DEFAULT 'open',
 edit_access VARCHAR(16) NOT NULL DEFAULT 'open',
 created_by_user_id BIGINT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 CONSTRAINT fk_item_column FOREIGN KEY (column_id) REFERENCES board_columns(id),
 CONSTRAINT fk_item_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE RESTRICT,
 INDEX items_column_position (column_id, position, id),
 INDEX items_backlog_position (backlog_position, id),
 INDEX items_project_position (project_id, column_id, position, id),
 INDEX items_project_deleted_at (project_id, deleted_at),
 INDEX idx_items_project_archived (project_id, archived_at, id),
 INDEX idx_items_project_updated (project_id, deleted_at, updated_at, id),
 INDEX idx_items_updated (deleted_at, updated_at, id),
 INDEX idx_items_done_archived_deleted (done_at, archived_at, deleted_at)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE TABLE board_settings (
 setting_key VARCHAR(64) PRIMARY KEY,
 setting_value VARCHAR(255) NOT NULL
) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
INSERT INTO board_settings(setting_key, setting_value) VALUES ('card_layout', 'pack'), ('active_project_id', '1');
-- IDs are used as the final sort key, so later columns naturally append.
INSERT INTO board_columns(id, project_id, project_ids, name, position) VALUES
 (1, 1, JSON_ARRAY(1), 'Todo', 0), (2, 1, JSON_ARRAY(1), 'Doing', 1), (3, 1, JSON_ARRAY(1), 'Done', 3),
 (4, 1, JSON_ARRAY(1), 'Review', 2), (5, 1, JSON_ARRAY(1), 'Close', 4);
INSERT INTO items(column_id,title,description,project_id) VALUES
(1,'ドラッグ＆ドロップでカードの移動・並べ替えを実装する','ボード上でカードをドラッグして列内の順番変更と別ステータスへの移動ができる。短いドラッグは詳細へ遷移する。詳細画面のステータス選択でも移動でき、移動先列の末尾に並ぶ。',1);
-- Keep in sync with backend/internal/kanban/comment_migrate.go (itemCommentsDDL).
CREATE TABLE IF NOT EXISTS item_comments (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 item_id BIGINT NOT NULL,
 author VARCHAR(60) NOT NULL DEFAULT '',
 body TEXT NOT NULL,
 created_by_user_id BIGINT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 CONSTRAINT fk_comment_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 INDEX comments_item_created (item_id, created_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/users_migrate.go (usersDDL).
CREATE TABLE IF NOT EXISTS users (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 login_name VARCHAR(80) NOT NULL,
 display_name VARCHAR(80) NOT NULL,
 password_hash VARCHAR(100) NOT NULL,
 role VARCHAR(16) NOT NULL,
 disabled TINYINT(1) NOT NULL DEFAULT 0,
 password_changed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 firebase_uid VARCHAR(128) NULL,
 hidden_chat_models JSON NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 UNIQUE KEY uq_users_login_name (login_name),
 UNIQUE KEY uq_users_firebase_uid (firebase_uid),
 CONSTRAINT chk_users_role CHECK (role IN ('admin', 'member'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
ALTER TABLE projects
 ADD CONSTRAINT fk_projects_created_by FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL;
CREATE TABLE IF NOT EXISTS project_members (
 project_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 PRIMARY KEY (project_id, user_id),
 INDEX project_members_user_id (user_id),
 CONSTRAINT fk_project_members_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_members_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS project_invitations (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 login_name VARCHAR(80) NOT NULL,
 user_id BIGINT NULL,
 invited_by_user_id BIGINT NOT NULL,
 created_at DATETIME(6) NOT NULL,
 declined_at DATETIME(6) NULL,
 UNIQUE KEY uq_project_invitations_login (project_id, login_name),
 INDEX project_invitations_user_id (user_id),
 INDEX project_invitations_invited_by (invited_by_user_id),
 CONSTRAINT fk_project_invitations_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_invitations_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
 CONSTRAINT fk_project_invitations_invited_by FOREIGN KEY (invited_by_user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS project_tech_docs (
 project_id BIGINT NOT NULL PRIMARY KEY,
 tech_stack MEDIUMTEXT NOT NULL,
 infrastructure MEDIUMTEXT NOT NULL,
 environments MEDIUMTEXT NOT NULL,
 notes MEDIUMTEXT NOT NULL,
 version BIGINT NOT NULL,
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_project_tech_docs_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_active_projects (
 user_id BIGINT NOT NULL PRIMARY KEY,
 project_id BIGINT NOT NULL,
 CONSTRAINT fk_user_active_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_active_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_hidden_projects (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_hidden_projects_project_id (project_id),
 CONSTRAINT fk_user_hidden_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_hidden_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_ai_daily_usage (
 user_id BIGINT NOT NULL,
 kind VARCHAR(16) NOT NULL,
 usage_date DATE NOT NULL,
 used INT NOT NULL,
 PRIMARY KEY (user_id, kind),
 CONSTRAINT fk_user_ai_daily_usage_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/ai_shared_usage_migrate.go.
CREATE TABLE IF NOT EXISTS ai_self_signup_usage (
 id TINYINT NOT NULL PRIMARY KEY,
 usage_date DATE NOT NULL,
 used INT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
INSERT IGNORE INTO ai_self_signup_usage (id, usage_date, used) VALUES (1, '2000-01-01', 0);
CREATE TABLE IF NOT EXISTS user_signups (
 user_id BIGINT NOT NULL PRIMARY KEY,
 ip_bucket VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 INDEX user_signups_created_at (created_at),
 CONSTRAINT fk_user_signups_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS trial_users (
 user_id BIGINT NOT NULL PRIMARY KEY,
 ip_bucket VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 writes INT NOT NULL DEFAULT 0,
 INDEX trial_users_created_at (created_at),
 INDEX trial_users_expires_at (expires_at),
 CONSTRAINT fk_trial_users_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_list_filters (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 board_query_text VARCHAR(200) NOT NULL DEFAULT '',
 board_status_ids JSON NOT NULL,
 board_label_ids JSON NOT NULL,
 backlog_query_text VARCHAR(200) NOT NULL DEFAULT '',
 backlog_status_ids JSON NOT NULL,
 backlog_label_ids JSON NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_list_filters_project_id (project_id),
 CONSTRAINT fk_user_list_filters_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_list_filters_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_header_menus (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 payload JSON NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_header_menus_project_id (project_id),
 CONSTRAINT fk_user_header_menus_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_header_menus_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS user_google_accounts (
 user_id BIGINT NOT NULL PRIMARY KEY,
 subject VARBINARY(255) NOT NULL UNIQUE,
 CONSTRAINT fk_google_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS user_github_accounts (
 user_id BIGINT NOT NULL PRIMARY KEY,
 github_id BIGINT NOT NULL UNIQUE,
 CONSTRAINT fk_github_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS user_oauth_accounts (
 user_id BIGINT NOT NULL,
 provider VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 subject VARBINARY(255) NOT NULL,
 PRIMARY KEY (user_id, provider),
 UNIQUE KEY uq_user_oauth_accounts_subject (provider, subject),
 CONSTRAINT fk_oauth_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB;
-- sessions.id stores SHA-256 hex of the cookie session ID (not the raw value).
-- Keep in sync with backend/internal/kanban/users_migrate.go (sessionsDDL / sessionIDHashMarkerDDL).
CREATE TABLE IF NOT EXISTS sessions (
 id VARCHAR(64) NOT NULL PRIMARY KEY, -- SHA-256 hex of cookie session ID
 user_id BIGINT NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 INDEX sessions_user_id (user_id),
 INDEX sessions_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/users_migrate.go (userAPIKeysDDL).
CREATE TABLE IF NOT EXISTS user_api_keys (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 user_id BIGINT NOT NULL,
 project_id BIGINT NULL,
 name VARCHAR(80) NOT NULL,
 key_prefix VARCHAR(16) NOT NULL,
 key_hash CHAR(64) NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 last_used_at DATETIME(3) NULL,
 revoked_at DATETIME(3) NULL,
 CONSTRAINT fk_user_api_keys_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 UNIQUE KEY uq_user_api_keys_hash (key_hash),
 INDEX user_api_keys_user_id (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- One-time wipe marker when switching to hashed session IDs (EnsureSessionIDsHashed).
CREATE TABLE IF NOT EXISTS session_id_hash_v1 (
 applied_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/security_audit_migrate.go (securityAuditEventsDDL).
CREATE TABLE IF NOT EXISTS security_audit_events (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 event VARCHAR(64) NOT NULL,
 outcome VARCHAR(16) NOT NULL,
 actor_user_id BIGINT NOT NULL,
 target_user_id BIGINT NOT NULL,
 client_ip VARCHAR(45) NOT NULL DEFAULT '',
 detail JSON NOT NULL,
 CONSTRAINT fk_security_audit_actor FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE RESTRICT,
 CONSTRAINT fk_security_audit_target FOREIGN KEY (target_user_id) REFERENCES users(id) ON DELETE RESTRICT,
 INDEX security_audit_created (created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/item_acl_migrate.go
ALTER TABLE items
  ADD CONSTRAINT fk_items_created_by FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL;
CREATE TABLE IF NOT EXISTS item_acl_entries (
 item_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 capability VARCHAR(8) NOT NULL,
 PRIMARY KEY (item_id, user_id, capability),
 CONSTRAINT fk_item_acl_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 CONSTRAINT fk_item_acl_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT chk_item_acl_capability CHECK (capability IN ('view', 'edit'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/sprint_migrate.go (sprintWeeklyRulesDDL / sprintsDDL / sprintItemsDDL).
CREATE TABLE IF NOT EXISTS sprint_weekly_rules (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(120) NOT NULL,
 goal TEXT NOT NULL,
 enabled TINYINT(1) NOT NULL DEFAULT 1,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_sprint_weekly_rules_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE RESTRICT,
 UNIQUE KEY uq_sprint_weekly_rules_project (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS sprints (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS sprint_items (
 sprint_id BIGINT NOT NULL,
 item_id BIGINT NOT NULL,
 position INT NOT NULL,
 PRIMARY KEY (sprint_id, item_id),
 CONSTRAINT fk_sprint_items_sprint FOREIGN KEY (sprint_id) REFERENCES sprints(id) ON DELETE CASCADE,
 CONSTRAINT fk_sprint_items_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 INDEX sprint_items_item (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/recurring_migrate.go (recurringRulesDDL).
CREATE TABLE IF NOT EXISTS recurring_rules (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(80) NOT NULL,
 title VARCHAR(200) NOT NULL,
 description TEXT NOT NULL,
 cron VARCHAR(64) NOT NULL,
 timezone VARCHAR(64) NOT NULL,
 column_id BIGINT NOT NULL,
 enabled TINYINT(1) NOT NULL DEFAULT 1,
 last_fired_at DATETIME(3) NULL,
 interval_weeks INT NOT NULL DEFAULT 1,
 interval_start DATE NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_recurring_rules_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX recurring_rules_project_id (project_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/code_lines_migrate.go (codeLineRecordsDDL).
CREATE TABLE IF NOT EXISTS code_line_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 product_lines BIGINT NOT NULL,
 test_lines BIGINT NOT NULL,
 branch VARCHAR(200) NOT NULL,
 commit_sha VARCHAR(64) NOT NULL DEFAULT '',
 note VARCHAR(500) NOT NULL DEFAULT '',
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_code_line_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX code_line_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Keep in sync with backend/internal/kanban/coverage_migrate.go (coverageRecordsDDL).
CREATE TABLE IF NOT EXISTS coverage_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 percent DECIMAL(4,1) NOT NULL,
 branch VARCHAR(200) NOT NULL,
 commit_sha VARCHAR(64) NOT NULL DEFAULT '',
 note VARCHAR(500) NOT NULL DEFAULT '',
 packages_json JSON NULL,
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_coverage_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX coverage_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/perf_migrate.go (perfRecordsDDL).
CREATE TABLE IF NOT EXISTS perf_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 label VARCHAR(200) NOT NULL,
 note VARCHAR(500) NULL,
 source VARCHAR(100) NULL,
 samples_json JSON NOT NULL,
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_perf_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX perf_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Keep in sync with boardRevisionDDL (backend/internal/kanban/board_revision_migrate.go).
CREATE TABLE IF NOT EXISTS board_revision (
 id TINYINT UNSIGNED NOT NULL PRIMARY KEY,
 revision BIGINT UNSIGNED NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
INSERT IGNORE INTO board_revision (id, revision) VALUES (1, 0);
-- Keep in sync with backend/internal/kanban/ai_chat_migrate.go (itemAIMessagesDDL / aiUsageDDL).
CREATE TABLE IF NOT EXISTS item_ai_messages (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 item_id BIGINT NOT NULL,
 role VARCHAR(16) NOT NULL,
 body TEXT NOT NULL,
 input_tokens INT NULL,
 output_tokens INT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 CONSTRAINT fk_ai_message_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 CONSTRAINT chk_ai_message_role CHECK (role IN ('user', 'assistant')),
 INDEX ai_messages_item_created (item_id, created_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/ai_project_conversation_migrate.go (projectAIConversationsDDL).
-- References users: must stay after the users table. project_ai_messages references it: must stay before that table.
CREATE TABLE IF NOT EXISTS project_ai_conversations (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 title VARCHAR(120) NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 CONSTRAINT fk_project_ai_conversation_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_ai_conversation_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 INDEX project_ai_conversations_scope (project_id, user_id, updated_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/ai_project_chat_migrate.go (projectAIMessagesDDL).
-- References users: must stay after the users table.
-- conversation_id stays NULLable: an older server may still add messages without it during a rollout.
CREATE TABLE IF NOT EXISTS project_ai_messages (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 role VARCHAR(16) NOT NULL,
 body TEXT NOT NULL,
 input_tokens INT NULL,
 output_tokens INT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 conversation_id BIGINT NULL,
 CONSTRAINT fk_project_ai_message_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_ai_message_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT chk_project_ai_message_role CHECK (role IN ('user', 'assistant')),
 INDEX project_ai_messages_scope (project_id, user_id, created_at, id),
 INDEX project_ai_messages_conversation (conversation_id, created_at, id),
 CONSTRAINT fk_project_ai_message_conversation FOREIGN KEY (conversation_id) REFERENCES project_ai_conversations(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/ai_project_proposal_repo.go (projectAIProposalsDDL)
-- and ai_project_proposal.go (projectAIProposalKindCheck for chk_project_ai_proposal_kind).
-- References project_ai_messages: must stay after that table.
CREATE TABLE IF NOT EXISTS project_ai_proposals (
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
 recurring_name VARCHAR(80) NULL,
 recurring_cron VARCHAR(64) NULL,
 recurring_timezone VARCHAR(64) NULL,
 state VARCHAR(16) NOT NULL DEFAULT 'pending',
 created_item_number BIGINT NULL,
 recurring_rule_id BIGINT NULL,
 created_recurring_rule_id BIGINT NULL,
 target_enabled TINYINT(1) NULL,
 base_enabled TINYINT(1) NULL,
 source_image_ids JSON NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 CONSTRAINT fk_project_ai_proposal_message FOREIGN KEY (message_id) REFERENCES project_ai_messages(id) ON DELETE CASCADE,
 CONSTRAINT chk_project_ai_proposal_kind CHECK (kind IN ('status_change', 'description_edit', 'item_create', 'recurring_create', 'recurring_set_enabled', 'recurring_delete', 'column_create')),
 CONSTRAINT chk_project_ai_proposal_state CHECK (state IN ('pending', 'applied', 'dismissed')),
 INDEX project_ai_proposals_message (message_id, id),
 INDEX project_ai_proposals_scope (project_id, user_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/ai_project_chat_image_migrate.go (projectAIChatImagesDDL).
-- References project_ai_messages: must stay after that table.
CREATE TABLE IF NOT EXISTS project_ai_chat_images (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 content_type VARCHAR(64) NOT NULL,
 bytes LONGBLOB NOT NULL,
 message_id BIGINT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 byte_size INT NOT NULL DEFAULT 0,
 CONSTRAINT fk_project_ai_chat_image_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_ai_chat_image_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_ai_chat_image_message FOREIGN KEY (message_id) REFERENCES project_ai_messages(id) ON DELETE CASCADE,
 INDEX project_ai_chat_images_pending (project_id, user_id, message_id, id),
 INDEX project_ai_chat_images_message (message_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS ai_usage (
 id TINYINT NOT NULL PRIMARY KEY,
 request_count BIGINT NOT NULL DEFAULT 0,
 input_tokens BIGINT NOT NULL DEFAULT 0,
 output_tokens BIGINT NOT NULL DEFAULT 0,
 limit_tokens BIGINT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
INSERT IGNORE INTO ai_usage (id, request_count, input_tokens, output_tokens, limit_tokens) VALUES (1, 0, 0, 0, NULL);
-- Keep in sync with backend/internal/kanban/attachment_migrate.go (itemAttachmentsDDL).
CREATE TABLE IF NOT EXISTS item_attachments (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 item_id BIGINT NOT NULL,
 comment_id BIGINT NULL,
 field VARCHAR(16) NOT NULL,
 object_key VARCHAR(512) NOT NULL,
 content_type VARCHAR(64) NOT NULL,
 byte_size INT NOT NULL,
 original_name VARCHAR(200) NOT NULL,
 created_by_user_id BIGINT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_attachment_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 CONSTRAINT fk_attachment_comment FOREIGN KEY (comment_id) REFERENCES item_comments(id) ON DELETE CASCADE,
 UNIQUE KEY uq_attachment_object_key (object_key),
 INDEX attachments_item_id (item_id, id),
 INDEX attachments_created_by (created_by_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/label_migrate.go (labelsDDL / itemLabelsDDL).
-- item_labels references items and labels: it must stay after both.
CREATE TABLE IF NOT EXISTS labels (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 name VARCHAR(40) NOT NULL,
 name_key VARCHAR(720) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
 color CHAR(7) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 UNIQUE KEY uq_labels_project_name_key (project_id, name_key),
 CONSTRAINT fk_labels_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS item_labels (
 item_id BIGINT NOT NULL,
 label_id BIGINT NOT NULL,
 PRIMARY KEY (item_id, label_id),
 INDEX idx_item_labels_label_item (label_id, item_id),
 CONSTRAINT fk_item_labels_item FOREIGN KEY (item_id) REFERENCES items(id) ON DELETE CASCADE,
 CONSTRAINT fk_item_labels_label FOREIGN KEY (label_id) REFERENCES labels(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- Keep in sync with backend/internal/kanban/roadmap_migrate.go.
CREATE TABLE IF NOT EXISTS roadmap_nodes (
 id BIGINT PRIMARY KEY AUTO_INCREMENT,
 project_id BIGINT NOT NULL,
 title VARCHAR(200) NOT NULL,
 description TEXT NOT NULL,
 position INT NOT NULL DEFAULT 0,
 canvas_x INT NOT NULL DEFAULT 0,
 canvas_y INT NOT NULL DEFAULT 0,
 parent_id BIGINT NULL,
 verified_at DATETIME(6) NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
 KEY idx_roadmap_nodes_project_position (project_id, position, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS roadmap_node_edges (
 id BIGINT PRIMARY KEY AUTO_INCREMENT,
 project_id BIGINT NOT NULL,
 from_node_id BIGINT NOT NULL,
 to_node_id BIGINT NOT NULL,
 UNIQUE KEY uq_roadmap_node_edges_from_to (from_node_id, to_node_id),
 KEY idx_roadmap_node_edges_project (project_id),
 KEY idx_roadmap_node_edges_to (to_node_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE TABLE IF NOT EXISTS roadmap_node_items (
 node_id BIGINT NOT NULL,
 item_id BIGINT NOT NULL,
 PRIMARY KEY (node_id, item_id),
 KEY idx_roadmap_node_items_item_id (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
