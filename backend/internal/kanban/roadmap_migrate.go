package kanban

import (
	"context"
	"fmt"
)

// InitializeRoadmapNodes creates roadmap_nodes and roadmap_node_items when they are missing.
func (r MySQLRepository) InitializeRoadmapNodes(ctx context.Context) error {
	_, err := r.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS roadmap_nodes (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  title VARCHAR(200) NOT NULL,
  description TEXT NOT NULL,
  position INT NOT NULL DEFAULT 0,
  verified_at DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  KEY idx_roadmap_nodes_project_position (project_id, position, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`)
	if err != nil {
		return fmt.Errorf("create roadmap_nodes: %w", err)
	}
	_, err = r.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS roadmap_node_items (
  node_id BIGINT NOT NULL,
  item_id BIGINT NOT NULL,
  PRIMARY KEY (node_id, item_id),
  KEY idx_roadmap_node_items_item_id (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`)
	if err != nil {
		return fmt.Errorf("create roadmap_node_items: %w", err)
	}
	return nil
}