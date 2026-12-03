package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

func encodeCoveragePackagesJSON(packages []CoveragePackage) (any, error) {
	if len(packages) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(packages)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func decodeCoveragePackagesJSON(raw sql.NullString) ([]CoveragePackage, error) {
	if !raw.Valid || raw.String == "" || raw.String == "null" {
		return []CoveragePackage{}, nil
	}
	var packages []CoveragePackage
	if err := json.Unmarshal([]byte(raw.String), &packages); err != nil {
		return nil, err
	}
	if packages == nil {
		packages = []CoveragePackage{}
	}
	return packages, nil
}

func (r MySQLRepository) ListCoverageRecords(ctx context.Context, projectID int64) ([]CoverageRecord, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT cr.id, cr.project_id, cr.percent, cr.branch, cr.commit_sha, cr.note, cr.packages_json,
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
		var packagesRaw sql.NullString
		if err = rows.Scan(
			&rec.ID, &rec.ProjectID, &rec.Percent, &rec.Branch, &rec.CommitSha, &rec.Note, &packagesRaw,
			&rec.CreatedByUserID, &rec.CreatedByName, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		packages, decErr := decodeCoveragePackagesJSON(packagesRaw)
		if decErr != nil {
			return nil, decErr
		}
		rec.Packages = packages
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
	packagesJSON, err := encodeCoveragePackagesJSON(in.Packages)
	if err != nil {
		return CoverageRecord{}, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO coverage_records(project_id, percent, branch, commit_sha, note, packages_json, created_by_user_id)
VALUES(?,?,?,?,?,?,?)`, projectID, in.Percent, in.Branch, in.CommitSha, in.Note, packagesJSON, userID)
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
	packages := in.Packages
	if packages == nil {
		packages = []CoveragePackage{}
	}
	return CoverageRecord{
		ID: id, ProjectID: projectID, Percent: in.Percent, Branch: in.Branch,
		CommitSha: in.CommitSha, Note: in.Note, Packages: packages, CreatedByUserID: userID,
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
