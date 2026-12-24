package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const labelProjectsMigrateLock = "scrumboard_label_projects_migrate"

// InitializeLabelProjects gives every label a project: labels used to be shared by all projects.
// It must run after InitializeLabels, InitializeProjects and InitializeColumnScopes.
//
// It runs at every start, not only the first: while a new version replaces an older one, the older
// server still attaches labels of other projects. The named lock keeps two instances that start
// together from both changing the table; it belongs to conn, while the work runs on the pool.
func (r MySQLRepository) InitializeLabelProjects(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("label projects connection: %w", err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, labelProjectsMigrateLock, migrateLockWaitSeconds)
	if err != nil {
		return fmt.Errorf("label projects migrate lock: %w", err)
	}
	defer release()
	if _, err := r.addColumnIfMissing(ctx, "labels", "project_id",
		`ALTER TABLE labels ADD COLUMN project_id BIGINT NULL AFTER id`); err != nil {
		return err
	}
	if err := r.addIndexIfMissing(ctx, "labels", "uq_labels_project_name_key",
		`ALTER TABLE labels ADD UNIQUE KEY uq_labels_project_name_key (project_id, name_key)`); err != nil {
		return err
	}
	shared, err := r.indexExists(ctx, "labels", "uq_labels_name_key")
	if err != nil {
		return fmt.Errorf("check uq_labels_name_key: %w", err)
	}
	if shared {
		if _, err := r.DB.ExecContext(ctx, `ALTER TABLE labels DROP INDEX uq_labels_name_key`); err != nil {
			return fmt.Errorf("drop uq_labels_name_key: %w", err)
		}
	}
	bound, err := r.foreignKeyExists(ctx, "labels", "fk_labels_project")
	if err != nil {
		return fmt.Errorf("check fk_labels_project: %w", err)
	}
	if err := r.splitLabelsByProject(ctx, !bound); err != nil {
		return fmt.Errorf("split labels by project: %w", err)
	}
	if bound {
		return nil
	}
	// One statement, so that no table is left with the NOT NULL but without the foreign key.
	if _, err := r.DB.ExecContext(ctx, `ALTER TABLE labels
 MODIFY project_id BIGINT NOT NULL,
 ADD CONSTRAINT fk_labels_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE`); err != nil {
		return fmt.Errorf("add fk_labels_project: %w", err)
	}
	return nil
}

// An older server can delete a project while nothing ties its labels to it.
const forgetDeletedLabelProjects = `UPDATE labels l LEFT JOIN projects p ON p.id=l.project_id
SET l.project_id=NULL
WHERE l.project_id IS NOT NULL AND p.id IS NULL`

// A label without a project goes to the smallest project that uses it, in the trash and the archive
// too, or to the first project (the argument) when nothing uses it. Of several with the same name
// for the same project, only the oldest is assigned; none is when the project has the name already.
const assignLabelProjects = `UPDATE labels l
JOIN (SELECT MIN(w.id) AS id, w.project_id, w.name_key
      FROM (SELECT n.id, n.name_key, COALESCE(MIN(c.project_id), ?) AS project_id
            FROM labels n
            LEFT JOIN item_labels il ON il.label_id=n.id
            LEFT JOIN items c ON c.id=il.item_id
            WHERE n.project_id IS NULL
            GROUP BY n.id, n.name_key) w
      GROUP BY w.project_id, w.name_key) d ON d.id=l.id
LEFT JOIN labels have ON have.project_id=d.project_id AND have.name_key=d.name_key
SET l.project_id=d.project_id
WHERE have.id IS NULL`

// repairLabelRows makes every item carry only labels of its own project, under the same names, and
// then drops the labels that are left without a project.
var repairLabelRows = []string{
	// Create what the project of the item lacks, even past MaxProjectLabels: the server must start.
	`INSERT INTO labels(project_id, name, name_key, color)
SELECT s.project_id, l.name, l.name_key, l.color
FROM (SELECT c.project_id, x.name_key, MIN(x.id) AS id
      FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels x ON x.id=il.label_id
      WHERE NOT (x.project_id <=> c.project_id)
      GROUP BY c.project_id, x.name_key) s
JOIN labels l ON l.id=s.id
LEFT JOIN labels have ON have.project_id=s.project_id AND have.name_key=s.name_key
WHERE have.id IS NULL
ORDER BY s.id, s.project_id`,
	// Attach the project's own label. IGNORE: the item may carry it already.
	`INSERT IGNORE INTO item_labels(item_id, label_id)
SELECT il.item_id, own.id
FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id
JOIN labels own ON own.project_id=c.project_id AND own.name_key=l.name_key
WHERE NOT (l.project_id <=> c.project_id)`,
	// Detach the others.
	`DELETE il FROM item_labels il JOIN items c ON c.id=il.item_id JOIN labels l ON l.id=il.label_id
WHERE NOT (l.project_id <=> c.project_id)`,
	// Nothing carries a label without a project any more.
	`DELETE FROM labels WHERE project_id IS NULL`,
}

// splitLabelsByProject moves the rows. It changes nothing when every label has a project and every
// item carries only labels of its own.
func (r MySQLRepository) splitLabelsByProject(ctx context.Context, projectsMayBeGone bool) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Every writer of items and labels queues here, those of an older server too.
	if _, err := lockColumnRows(ctx, tx); err != nil {
		return err
	}
	// Not listAllProjects: it reads columns that later migrations add. NULL when there is no project.
	var first sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM projects ORDER BY position, id LIMIT 1`).Scan(&first); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if projectsMayBeGone {
		if _, err := tx.ExecContext(ctx, forgetDeletedLabelProjects); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, assignLabelProjects, first); err != nil {
		return err
	}
	for _, q := range repairLabelRows {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
