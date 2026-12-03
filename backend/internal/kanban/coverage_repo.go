package kanban

import (
	"context"
	"time"
)

func (r MySQLRepository) ListCoverageRecords(ctx context.Context, projectID int64) ([]CoverageRecord, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT cr.id, cr.project_id, cr.percent, cr.branch, cr.commit_sha, cr.note,
       cr.created_by_user_id, COALESCE(u.display_name, ''), cr.created_at
FROM coverage_records cr
LEFT JOIN users u ON u.id = cr.created_by_user_id
WHERE cr.project_id=?
ORDER BY cr.created_at DESC, cr.id DESC
LIMIT ?`, projectID, coverageListLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []CoverageRecord{}
	for rows.Next() {
		var rec CoverageRecord
		if err = rows.Scan(
			&rec.ID, &rec.ProjectID, &rec.Percent, &rec.Branch, &rec.CommitSha, &rec.Note,
			&rec.CreatedByUserID, &rec.CreatedByName, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, rec)
	}
	return list, rows.Err()
}

func (r MySQLRepository) CreateCoverageRecord(ctx context.Context, projectID, userID int64, in PreparedCoverageInput) (CoverageRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return CoverageRecord{}, err
	}
	defer tx.Rollback()
	if err = ensureProjectExistsTx(ctx, tx, projectID); err != nil {
		return CoverageRecord{}, err
	}
	var displayName string
	err = tx.QueryRowContext(ctx, `SELECT display_name FROM users WHERE id=?`, userID).Scan(&displayName)
	if err != nil {
		return CoverageRecord{}, dbError(err)
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO coverage_records(project_id, percent, branch, commit_sha, note, created_by_user_id)
VALUES(?,?,?,?,?,?)`, projectID, in.Percent, in.Branch, in.CommitSha, in.Note, userID)
	if err != nil {
		return CoverageRecord{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return CoverageRecord{}, err
	}
	var createdAt time.Time
	err = tx.QueryRowContext(ctx, `SELECT created_at FROM coverage_records WHERE id=?`, id).Scan(&createdAt)
	if err != nil {
		return CoverageRecord{}, err
	}
	if err = tx.Commit(); err != nil {
		return CoverageRecord{}, err
	}
	return CoverageRecord{
		ID: id, ProjectID: projectID, Percent: in.Percent, Branch: in.Branch,
		CommitSha: in.CommitSha, Note: in.Note, CreatedByUserID: userID,
		CreatedByName: displayName, CreatedAt: createdAt,
	}, nil
}

func (r MySQLRepository) DeleteCoverageRecord(ctx context.Context, projectID, id int64) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM coverage_records WHERE id=? AND project_id=?`, id, projectID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
