package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (user_list_filters, user_header_menus).
const userListFiltersDDL = `CREATE TABLE IF NOT EXISTS user_list_filters (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const userHeaderMenusDDL = `CREATE TABLE IF NOT EXISTS user_header_menus (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 payload JSON NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_header_menus_project_id (project_id),
 CONSTRAINT fk_user_header_menus_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_header_menus_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const userViewSettingsMigrateLock = "scrumboard_user_view_settings_migrate"

// everyoneWithAccess pairs the shared row w with each user and each project that user may use.
const everyoneWithAccess = ` JOIN users u JOIN projects p
LEFT JOIN project_members m ON m.project_id=p.id AND m.user_id=u.id
WHERE w.id=1 AND (u.role='` + RoleAdmin + `' OR m.user_id IS NOT NULL)`

// sharedViewSettings are the settings that used to be one row for everybody. marker is the key in
// board_settings that tells that the row was handed out: it holds search words, so users and
// projects that come later must not get it.
var sharedViewSettings = []struct{ marker, handOut string }{
	{"list_filter_split", `INSERT INTO user_list_filters(user_id, project_id,
 board_query_text, board_status_ids, board_label_ids, backlog_query_text, backlog_status_ids, backlog_label_ids)
SELECT u.id, p.id,
 w.board_query_text, w.board_status_ids, w.board_label_ids, w.backlog_query_text, w.backlog_status_ids, w.backlog_label_ids
FROM workspace_list_filter w` + everyoneWithAccess},
	{"header_menu_split", `INSERT INTO user_header_menus(user_id, project_id, payload)
SELECT u.id, p.id, w.payload FROM workspace_header_menu w` + everyoneWithAccess},
}

// InitializeUserViewSettings creates the list filter and the header menu each user keeps for each
// project, and fills them once from the row everybody used to share. It must run after
// InitializeListFilter, InitializeHeaderMenu and InitializeProjectMembers.
func (r MySQLRepository) InitializeUserViewSettings(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("user view settings connection: %w", err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, userViewSettingsMigrateLock, migrateLockWaitSeconds)
	if err != nil {
		return fmt.Errorf("user view settings migrate lock: %w", err)
	}
	defer release()
	for _, ddl := range []string{userListFiltersDDL, userHeaderMenusDDL} {
		if _, err := r.DB.ExecContext(ctx, ddl); err != nil {
			return fmt.Errorf("create user view settings: %w", err)
		}
	}
	for _, s := range sharedViewSettings {
		if err := r.runOnce(ctx, s.marker, s.handOut); err != nil {
			return fmt.Errorf("%s: %w", s.marker, err)
		}
	}
	return nil
}
