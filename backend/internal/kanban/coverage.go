package kanban

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxCoverageBranch       = 200
	maxCoverageCommitSha    = 64
	maxCoverageNote         = 500
	maxCoveragePackageName  = 200
	maxCoveragePackageCount = 500
	coverageListLimit       = 200
)

// Breakdown units of a coverage snapshot.
const (
	CoveragePackageKindDirectory = "directory"
	CoveragePackageKindFile      = "file"
	CoveragePackageKindComponent = "component"
)

// CoveragePackage is one breakdown line (directory, file or component) in a coverage snapshot.
// Kind is always one of the CoveragePackageKind* values in responses; JSON stored before kinds
// existed (#287) lacks it, and withLegacyKinds fills it on read.
type CoveragePackage struct {
	Name    string  `json:"name"`
	Percent float64 `json:"percent"`
	Kind    string  `json:"kind"`
}

// CoveragePackageInput is one breakdown line as sent by clients.
// Kind nil (omitted or JSON null) means directory; an empty string is invalid.
type CoveragePackageInput struct {
	Name    string  `json:"name"`
	Percent float64 `json:"percent"`
	Kind    *string `json:"kind"`
}

// CoverageRecord is a test-coverage snapshot for a project, registered via the API.
type CoverageRecord struct {
	ID              int64             `json:"id"`
	ProjectID       int64             `json:"projectId"`
	Percent         float64           `json:"percent"`
	Branch          string            `json:"branch"`
	CommitSha       string            `json:"commitSha"`
	Note            string            `json:"note"`
	Packages        []CoveragePackage `json:"packages"`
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
