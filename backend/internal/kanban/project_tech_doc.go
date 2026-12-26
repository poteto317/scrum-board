package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

const maxTechDocFieldLen = 10000

var ErrTechDocConflict = errors.New("tech doc conflict")

// ProjectTechDoc is what the members wrote about the technology of a project. Version is 0, and
// UpdatedAt nil, until it is saved for the first time.
type ProjectTechDoc struct {
	TechStack      string     `json:"techStack"`
	Infrastructure string     `json:"infrastructure"`
	Environments   string     `json:"environments"`
	Notes          string     `json:"notes"`
	Version        int64      `json:"version"`
	UpdatedAt      *time.Time `json:"updatedAt"`
}

func (d ProjectTechDoc) fits() bool {
	for _, field := range []string{d.TechStack, d.Infrastructure, d.Environments, d.Notes} {
		if utf8.RuneCountInString(field) > maxTechDocFieldLen {
			return false
		}
	}
	return true
}

// GetProjectTechDoc returns the empty document when nothing was written yet.
func (r MySQLRepository) GetProjectTechDoc(ctx context.Context, projectID int64) (ProjectTechDoc, error) {
	exists, err := r.ProjectExists(ctx, projectID)
	if err != nil {
		return ProjectTechDoc{}, err
	}
	if !exists {
		return ProjectTechDoc{}, ErrNotFound
	}
	var d ProjectTechDoc
	err = r.DB.QueryRowContext(ctx, `
SELECT tech_stack, infrastructure, environments, notes, version, updated_at
  FROM project_tech_docs WHERE project_id=?`, projectID).
		Scan(&d.TechStack, &d.Infrastructure, &d.Environments, &d.Notes, &d.Version, &d.UpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ProjectTechDoc{}, fmt.Errorf("get tech doc of project %d: %w", projectID, err)
	}
	return d, nil
}

// PutProjectTechDoc writes d over the version d.Version. The check is part of the write itself, so
// nothing can get in between.
func (r MySQLRepository) PutProjectTechDoc(ctx context.Context, projectID int64, d ProjectTechDoc) (ProjectTechDoc, error) {
	exists, err := r.ProjectExists(ctx, projectID)
	if err != nil {
		return ProjectTechDoc{}, err
	}
	if !exists {
		return ProjectTechDoc{}, ErrNotFound
	}
	written, err := r.writeTechDoc(ctx, projectID, d)
	if err != nil {
		return ProjectTechDoc{}, err
	}
	current, err := r.GetProjectTechDoc(ctx, projectID)
	if err != nil {
		return ProjectTechDoc{}, err
	}
	if !written {
		return current, ErrTechDocConflict
	}
	return current, nil
}

// writeTechDoc reports false when the stored version is not d.Version.
func (r MySQLRepository) writeTechDoc(ctx context.Context, projectID int64, d ProjectTechDoc) (bool, error) {
	if d.Version == 0 {
		_, err := r.DB.ExecContext(ctx, `
INSERT INTO project_tech_docs(project_id, tech_stack, infrastructure, environments, notes, version)
VALUES(?, ?, ?, ?, ?, 1)`, projectID, d.TechStack, d.Infrastructure, d.Environments, d.Notes)
		var m *mysql.MySQLError
		if errors.As(err, &m) {
			switch m.Number {
			case 1062:
				return false, nil
			case 1452:
				return false, ErrNotFound // the project was deleted after the check
			}
		}
		if err != nil {
			return false, fmt.Errorf("add tech doc of project %d: %w", projectID, err)
		}
		return true, nil
	}
	res, err := r.DB.ExecContext(ctx, `
UPDATE project_tech_docs
   SET tech_stack=?, infrastructure=?, environments=?, notes=?, version=version+1
 WHERE project_id=? AND version=?`, d.TechStack, d.Infrastructure, d.Environments, d.Notes, projectID, d.Version)
	if err != nil {
		return false, fmt.Errorf("update tech doc of project %d: %w", projectID, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
