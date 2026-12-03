package kanban

import (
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

// CoverageRecord is a manual test-coverage snapshot for a project.
type CoverageRecord struct {
	ID              int64     `json:"id"`
	ProjectID       int64     `json:"projectId"`
	Percent         float64   `json:"percent"`
	Branch          string    `json:"branch"`
	CommitSha       string    `json:"commitSha"`
	Note            string    `json:"note"`
	CreatedByUserID int64     `json:"createdByUserId"`
	CreatedByName   string    `json:"createdByName"`
	CreatedAt       time.Time `json:"createdAt"`
}

type CoverageRecordInput struct {
	// Percent is required on create; nil / omitted is rejected (0 is allowed when present).
	Percent   *float64 `json:"percent"`
	Branch    string   `json:"branch"`
	CommitSha string   `json:"commitSha"`
	Note      string   `json:"note"`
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

// preparedCoverageInput is validated create data for persistence.
type preparedCoverageInput struct {
	Percent   float64
	Branch    string
	CommitSha string
	Note      string
}

// prepareCoverageRecordInput normalizes create input. problem is a Japanese message for the client when invalid.
func prepareCoverageRecordInput(in CoverageRecordInput) (out preparedCoverageInput, problem string) {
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
	return preparedCoverageInput{Percent: percent, Branch: branch, CommitSha: commitSha, Note: note}, ""
}
