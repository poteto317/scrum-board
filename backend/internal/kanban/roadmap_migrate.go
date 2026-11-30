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
  canvas_x INT NOT NULL DEFAULT 0,
  canvas_y INT NOT NULL DEFAULT 0,
  parent_id BIGINT NULL,
  verified_at DATETIME(6) NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  KEY idx_roadmap_nodes_project_position (project_id, position, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`)
	if err != nil {
		return fmt.Errorf("create roadmap_nodes: %w", err)
	}
	for _, c := range []struct {
		name string
		ddl  string
	}{
		{"canvas_x", "ALTER TABLE roadmap_nodes ADD COLUMN canvas_x INT NOT NULL DEFAULT 0"},
		{"canvas_y", "ALTER TABLE roadmap_nodes ADD COLUMN canvas_y INT NOT NULL DEFAULT 0"},
		{"parent_id", "ALTER TABLE roadmap_nodes ADD COLUMN parent_id BIGINT NULL"},
	} {
		ok, err := r.columnExists(ctx, "roadmap_nodes", c.name)
		if err != nil {
			return fmt.Errorf("check roadmap_nodes.%s: %w", c.name, err)
		}
		if ok {
			continue
		}
		if _, err = r.DB.ExecContext(ctx, c.ddl); err != nil {
			return fmt.Errorf("add roadmap_nodes.%s: %w", c.name, err)
		}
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
	_, err = r.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS roadmap_node_edges (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  from_node_id BIGINT NOT NULL,
  to_node_id BIGINT NOT NULL,
  UNIQUE KEY uq_roadmap_node_edges_from_to (from_node_id, to_node_id),
  KEY idx_roadmap_node_edges_project (project_id),
  KEY idx_roadmap_node_edges_to (to_node_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`)
	if err != nil {
		return fmt.Errorf("create roadmap_node_edges: %w", err)
	}
	return nil
}