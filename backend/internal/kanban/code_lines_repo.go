package kanban

import (
	"context"
)

func (r MySQLRepository) ListCodeLineRecords(ctx context.Context, projectID int64) ([]CodeLineRecord, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT cl.id, cl.project_id, cl.product_lines, cl.test_lines, cl.branch, cl.commit_sha, cl.note,
       cl.created_by_user_id, COALESCE(u.display_name, ''), cl.created_at
FROM code_line_records cl
LEFT JOIN users u ON u.id = cl.created_by_user_id
WHERE cl.project_id=?
ORDER BY cl.created_at DESC, cl.id DESC
LIMIT ?`, projectID, codeLineListLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []CodeLineRecord{}
	for rows.Next() {
		var rec CodeLineRecord
		if err = rows.Scan(
			&rec.ID, &rec.ProjectID, &rec.ProductLines, &rec.TestLines, &rec.Branch, &rec.CommitSha, &rec.Note,
			&rec.CreatedByUserID, &rec.CreatedByName, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, rec)
	}
	return list, rows.Err()
}

func (r MySQLRepository) CreateCodeLineRecord(ctx context.Context, projectID, userID int64, in PreparedCodeLineInput) (CodeLineRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return CodeLineRecord{}, err
	}
	defer tx.Rollback()
	if err = ensureProjectExistsTx(ctx, tx, projectID); err != nil {
		return CodeLineRecord{}, err
	}
	rec := CodeLineRecord{
		ProjectID: projectID, ProductLines: in.ProductLines, TestLines: in.TestLines,
		Branch: in.Branch, CommitSha: in.CommitSha, Note: in.Note, CreatedByUserID: userID,
	}
	err = tx.QueryRowContext(ctx, `SELECT display_name FROM users WHERE id=?`, userID).Scan(&rec.CreatedByName)
	if err != nil {
		return CodeLineRecord{}, dbError(err)
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO code_line_records(project_id, product_lines, test_lines, branch, commit_sha, note, created_by_user_id)
VALUES(?,?,?,?,?,?,?)`, projectID, in.ProductLines, in.TestLines, in.Branch, in.CommitSha, in.Note, userID)
	if err != nil {
		return CodeLineRecord{}, err
	}
	if rec.ID, err = res.LastInsertId(); err != nil {
		return CodeLineRecord{}, err
	}
	err = tx.QueryRowContext(ctx, `SELECT created_at FROM code_line_records WHERE id=?`, rec.ID).Scan(&rec.CreatedAt)
	if err != nil {
		return CodeLineRecord{}, err
	}
	if err = tx.Commit(); err != nil {
		return CodeLineRecord{}, err
	}
	return rec, nil
}

func (r MySQLRepository) DeleteCodeLineRecord(ctx context.Context, projectID, id int64) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM code_line_records WHERE id=? AND project_id=?`, id, projectID)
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
