package kanban

// Keep in sync with database/init/001_schema.sql (project_ai_chat_images).
const projectAIChatImagesDDL = `CREATE TABLE IF NOT EXISTS project_ai_chat_images (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  project_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL,
  content_type VARCHAR(64) NOT NULL,
  bytes MEDIUMBLOB NOT NULL,
  message_id BIGINT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  CONSTRAINT fk_project_ai_chat_image_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
  CONSTRAINT fk_project_ai_chat_image_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
  CONSTRAINT fk_project_ai_chat_image_message FOREIGN KEY (message_id) REFERENCES project_ai_messages(id) ON DELETE CASCADE,
  INDEX project_ai_chat_images_pending (project_id, user_id, message_id, id),
  INDEX project_ai_chat_images_message (message_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`
