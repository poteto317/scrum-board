package kanban

import (
	"context"
	"time"
)

const (
	maxCodeLines      int64 = 1_000_000_000
	codeLineListLimit       = 200
)

// CodeLineRecord is a snapshot of a project's product and test code line counts.
type CodeLineRecord struct {
	ID              int64     `json:"id"`
	ProjectID       int64     `json:"projectId"`
	ProductLines    int64     `json:"productLines"`
	TestLines       int64     `json:"testLines"`
	Branch          string    `json:"branch"`
	CommitSha       string    `json:"commitSha"`
	Note            string    `json:"note"`
	CreatedByUserID int64     `json:"createdByUserId"`
	CreatedByName   string    `json:"createdByName"`
	CreatedAt       time.Time `json:"createdAt"`
}

type CodeLineRecordInput struct {
	// Both counts are required on create; nil / omitted is rejected (0 is allowed when present).
	ProductLines *int64 `json:"productLines"`
	TestLines    *int64 `json:"testLines"`
	Branch       string `json:"branch"`
	CommitSha    string `json:"commitSha"`
	Note         string `json:"note"`
}

// PreparedCodeLineInput is validated create data for persistence.
type PreparedCodeLineInput struct {
	ProductLines int64
	TestLines    int64
	Branch       string
	CommitSha    string
	Note         string
}

// CodeLineRepository stores line count records. List returns at most codeLineListLimit records,
// newest first. Create returns ErrNotFound for a missing project or user; Delete for a missing
// record or another project's. CreatedByName is the display name at read time.
type CodeLineRepository interface {
	ListCodeLineRecords(ctx context.Context, projectID int64) ([]CodeLineRecord, error)
	CreateCodeLineRecord(ctx context.Context, projectID, userID int64, in PreparedCodeLineInput) (CodeLineRecord, error)
	DeleteCodeLineRecord(ctx context.Context, projectID, id int64) error
}

func validCodeLineCount(v *int64) bool {
	return v != nil && *v >= 0 && *v <= maxCodeLines
}

// prepareCodeLineRecordInput normalizes create input. problem is a Japanese message for the client
// when invalid. Branch, commit and note follow the coverage records' rules.
func prepareCodeLineRecordInput(in CodeLineRecordInput) (out PreparedCodeLineInput, problem string) {
	if !validCodeLineCount(in.ProductLines) || !validCodeLineCount(in.TestLines) {
		return out, "行数は 0〜1,000,000,000 の整数で指定してください。"
	}
	branch, ok := NormalizeCoverageBranch(in.Branch)
	if !ok {
		return out, "ブランチは1〜200文字で入力してください。"
	}
	commitSha, ok := NormalizeCoverageCommitSha(in.CommitSha)
	if !ok {
		return out, "コミットは64文字以内で入力してください。"
	}
	note, ok := NormalizeCoverageNote(in.Note)
	if !ok {
		return out, "メモは500文字以内で入力してください。"
	}
	return PreparedCodeLineInput{
		ProductLines: *in.ProductLines, TestLines: *in.TestLines, Branch: branch, CommitSha: commitSha, Note: note,
	}, ""
}
