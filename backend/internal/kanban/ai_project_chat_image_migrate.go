package kanban

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Keep in sync with database/init/001_schema.sql (project_ai_chat_images).
// bytes is LONGBLOB (a video is up to 25 MiB; MEDIUMBLOB holds about 16 MiB). A table made with
// MEDIUMBLOB is changed by migrateProjectAIChatImageBytes.
const projectAIChatImagesDDL = `CREATE TABLE IF NOT EXISTS project_ai_chat_images (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// migrateProjectAIChatImageBytes changes bytes from MEDIUMBLOB to LONGBLOB when the column still
// is MEDIUMBLOB (read from information_schema first, so a start that finds LONGBLOB does not
// rebuild the table).
func migrateProjectAIChatImageBytes(ctx context.Context, conn *sql.Conn) error {
	var dataType string
	err := conn.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_chat_images' AND COLUMN_NAME = 'bytes'`).Scan(&dataType)
	if err != nil {
		return fmt.Errorf("check project_ai_chat_images.bytes: %w", err)
	}
	if !strings.EqualFold(dataType, "mediumblob") {
		return nil
	}
	if _, err = conn.ExecContext(ctx, `ALTER TABLE project_ai_chat_images MODIFY bytes LONGBLOB NOT NULL`); err != nil {
		return fmt.Errorf("alter project_ai_chat_images.bytes: %w", err)
	}
	return nil
}

// migrateProjectAIChatImageSizes adds byte_size, so that adding up the sizes does not read the images, and
// fills it in. It fills on every start: an older server still writes rows with 0.
func migrateProjectAIChatImageSizes(ctx context.Context, conn *sql.Conn) error {
	var columns int
	err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_chat_images' AND COLUMN_NAME = 'byte_size'`).Scan(&columns)
	if err != nil {
		return fmt.Errorf("check project_ai_chat_images.byte_size: %w", err)
	}
	if columns == 0 {
		if _, err := conn.ExecContext(ctx, `ALTER TABLE project_ai_chat_images ADD COLUMN byte_size INT NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add project_ai_chat_images.byte_size: %w", err)
		}
	}
	ids, err := queryIDs(ctx, conn, `SELECT id FROM project_ai_chat_images WHERE byte_size = 0`)
	if err != nil {
		return fmt.Errorf("list project_ai_chat_images without a size: %w", err)
	}
	return fillChatImageSizes(ctx, conn, ids)
}
