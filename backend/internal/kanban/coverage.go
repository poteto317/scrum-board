package kanban

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxCoverageBranch    = 200
	maxCoverageCommitSha = 64
	maxCoverageNote      = 500
	coverageListLimit    = 200
)

// CoverageRecord is a test-coverage snapshot for a project, registered via the API.
type CoverageRecord struct {
	ID              int64             `json:"id"`
	ProjectID       int64             `json:"projectId"`
	Percent         float64           `json:"percent"`
	Branch          string            `json:"branch"`
	CommitSha       string            `json:"commitSha"`
	Note            string            `json:"note"`
	Packages        []CoveragePackage `json:"packages"`
	PackageCount    int               `json:"packageCount"`
	CreatedByUserID int64             `json:"createdByUserId"`
	CreatedByName   string            `json:"createdByName"`
	CreatedAt       time.Time         `json:"createdAt"`
}

type CoverageRecordInput struct {
	// Percent is required on create; nil / omitted is rejected (0 is allowed when present).
	Percent   *float64               `json:"percent"`
	Branch    string                 `json:"branch"`
	CommitSha string                 `json:"commitSha"`
	Note      string                 `json:"note"`
	Packages  []CoveragePackageInput `json:"packages"`
}

// CoverageRepository stores coverage records. List returns at most coverageListLimit records, newest
// first, without packages. Create returns ErrNotFound for a missing project or user; Get and Delete
// for a missing record or another project's. CreatedByName is the display name at read time.
type CoverageRepository interface {
	ListCoverageRecords(ctx context.Context, projectID int64) ([]CoverageRecord, error)
	GetCoverageRecord(ctx context.Context, projectID, id int64) (CoverageRecord, error)
	CreateCoverageRecord(ctx context.Context, projectID, userID int64, in PreparedCoverageInput) (CoverageRecord, error)
	DeleteCoverageRecord(ctx context.Context, projectID, id int64) error
}

func NormalizeCoveragePercent(v float64) (float64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	rounded := math.Round(v*10) / 10
	if rounded < 0 || rounded > 100 {
		return 0, false
	}
	return rounded, true
}

func NormalizeCoverageBranch(raw string) (string, bool) {
	branch := strings.TrimSpace(raw)
	if branch == "" || utf8.RuneCountInString(branch) > maxCoverageBranch {
		return "", false
	}
	return branch, true
}

func NormalizeCoverageCommitSha(raw string) (string, bool) {
	sha := strings.TrimSpace(raw)
	if utf8.RuneCountInString(sha) > maxCoverageCommitSha {
		return "", false
	}
	return sha, true
}

func NormalizeCoverageNote(raw string) (string, bool) {
	if utf8.RuneCountInString(raw) > maxCoverageNote {
		return "", false
	}
	return raw, true
}

// PreparedCoverageInput is validated create data for persistence.
type PreparedCoverageInput struct {
	Percent   float64
	Branch    string
	CommitSha string
	Note      string
	Packages  []CoveragePackage
}

// prepareCoverageRecordInput normalizes create input. problem is a Japanese message for the client when invalid.
func prepareCoverageRecordInput(in CoverageRecordInput) (out PreparedCoverageInput, problem string) {
	if in.Percent == nil {
		return out, "カバー率は 0〜100（小数第1位まで）で指定してください。"
	}
	percent, ok := NormalizeCoveragePercent(*in.Percent)
	if !ok {
		return out, "カバー率は 0〜100（小数第1位まで）で指定してください。"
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
	packages, ok := NormalizeCoveragePackages(in.Packages)
	if !ok {
		return out, coveragePackagesProblem()
	}
	return PreparedCoverageInput{
		Percent: percent, Branch: branch, CommitSha: commitSha, Note: note, Packages: packages,
	}, ""
}
