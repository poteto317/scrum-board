package kanban

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

func encodePerfSamplesJSON(samples []PerfSample) (string, error) {
	b, err := json.Marshal(samples)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodePerfSamplesJSON(raw string) ([]PerfSample, error) {
	if raw == "" || raw == "null" {
		return []PerfSample{}, nil
	}
	var samples []PerfSample
	if err := json.Unmarshal([]byte(raw), &samples); err != nil {
		return nil, err
	}
	if samples == nil {
		samples = []PerfSample{}
	}
	return samples, nil
}

func (r MySQLRepository) ListPerfRecords(ctx context.Context, projectID int64) ([]PerfRecord, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT pr.id, pr.project_id, pr.label, pr.note, pr.source, pr.samples_json,
       pr.created_by_user_id, COALESCE(u.display_name, ''), pr.created_at
FROM perf_records pr
LEFT JOIN users u ON u.id = pr.created_by_user_id
WHERE pr.project_id=?
ORDER BY pr.created_at DESC, pr.id DESC
LIMIT ?`, projectID, perfListLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []PerfRecord{}
	for rows.Next() {
		var rec PerfRecord
		var note, source sql.NullString
		var samplesRaw string
		if err = rows.Scan(
			&rec.ID, &rec.ProjectID, &rec.Label, &note, &source, &samplesRaw,
			&rec.CreatedByUserID, &rec.CreatedByName, &rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		if note.Valid {
			v := note.String
			rec.Note = &v
		}
		if source.Valid {
			v := source.String
			rec.Source = &v
		}
		samples, decErr := decodePerfSamplesJSON(samplesRaw)
		if decErr != nil {
			return nil, decErr
		}
		rec.Samples = samples
		applyPerfSampleSummary(&rec)
		// List omits sample bodies (FE loads via GET by id). Keep [] key.
		rec.Samples = []PerfSample{}
		list = append(list, rec)
	}
	return list, rows.Err()
}

func (r MySQLRepository) GetPerfRecord(ctx context.Context, projectID, id int64) (PerfRecord, error) {
	var rec PerfRecord
	var note, source sql.NullString
	var samplesRaw string
	err := r.DB.QueryRowContext(ctx, `
SELECT pr.id, pr.project_id, pr.label, pr.note, pr.source, pr.samples_json,
       pr.created_by_user_id, COALESCE(u.display_name, ''), pr.created_at
FROM perf_records pr
LEFT JOIN users u ON u.id = pr.created_by_user_id
WHERE pr.id=? AND pr.project_id=?`, id, projectID).Scan(
		&rec.ID, &rec.ProjectID, &rec.Label, &note, &source, &samplesRaw,
		&rec.CreatedByUserID, &rec.CreatedByName, &rec.CreatedAt,
	)
	if err != nil {
		return PerfRecord{}, dbError(err)
	}
	if note.Valid {
		v := note.String
		rec.Note = &v
	}
	if source.Valid {
		v := source.String
		rec.Source = &v
	}
	samples, decErr := decodePerfSamplesJSON(samplesRaw)
	if decErr != nil {
		return PerfRecord{}, decErr
	}
	rec.Samples = samples
	applyPerfSampleSummary(&rec)
	return rec, nil
}

func (r MySQLRepository) CreatePerfRecord(ctx context.Context, projectID, userID int64, in PreparedPerfInput) (PerfRecord, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return PerfRecord{}, err
	}
	defer tx.Rollback()
	if err = ensureProjectExistsTx(ctx, tx, projectID); err != nil {
		return PerfRecord{}, err
	}
	var displayName string
	err = tx.QueryRowContext(ctx, `SELECT display_name FROM users WHERE id=?`, userID).Scan(&displayName)
	if err != nil {
		return PerfRecord{}, dbError(err)
	}
	samplesJSON, err := encodePerfSamplesJSON(in.Samples)
	if err != nil {
		return PerfRecord{}, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO perf_records(project_id, label, note, source, samples_json, created_by_user_id)
VALUES(?,?,?,?,?,?)`, projectID, in.Label, nullablePerfText(in.Note), nullablePerfText(in.Source), samplesJSON, userID)
	if err != nil {
		return PerfRecord{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return PerfRecord{}, err
	}
	var createdAt time.Time
	err = tx.QueryRowContext(ctx, `SELECT created_at FROM perf_records WHERE id=?`, id).Scan(&createdAt)
	if err != nil {
		return PerfRecord{}, err
	}
	if err = tx.Commit(); err != nil {
		return PerfRecord{}, err
	}
	samples := in.Samples
	if samples == nil {
		samples = []PerfSample{}
	}
	out := PerfRecord{
		ID: id, ProjectID: projectID, Label: in.Label, Note: in.Note, Source: in.Source,
		Samples: samples, CreatedByUserID: userID, CreatedByName: displayName, CreatedAt: createdAt,
	}
	applyPerfSampleSummary(&out)
	return out, nil
}

func (r MySQLRepository) DeletePerfRecord(ctx context.Context, projectID, id int64) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM perf_records WHERE id=? AND project_id=?`, id, projectID)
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

func nullablePerfText(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}
