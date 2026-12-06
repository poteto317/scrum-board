package kanban

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits of a coverage breakdown (all kinds together).
const (
	maxCoveragePackageName  = 200
	maxCoveragePackageCount = 500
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

// NormalizeCoveragePackageKind maps nil to directory and accepts only the exact kind names after trimming.
func NormalizeCoveragePackageKind(raw *string) (string, bool) {
	if raw == nil {
		return CoveragePackageKindDirectory, true
	}
	switch kind := strings.TrimSpace(*raw); kind {
	case CoveragePackageKindDirectory, CoveragePackageKindFile, CoveragePackageKindComponent:
		return kind, true
	default:
		return "", false
	}
}

func NormalizeCoveragePackages(in []CoveragePackageInput) ([]CoveragePackage, bool) {
	if len(in) == 0 {
		return []CoveragePackage{}, true
	}
	if len(in) > maxCoveragePackageCount {
		return nil, false
	}
	out := make([]CoveragePackage, 0, len(in))
	for _, p := range in {
		name := strings.TrimSpace(p.Name)
		if name == "" || utf8.RuneCountInString(name) > maxCoveragePackageName {
			return nil, false
		}
		percent, ok := NormalizeCoveragePercent(p.Percent)
		if !ok {
			return nil, false
		}
		kind, ok := NormalizeCoveragePackageKind(p.Kind)
		if !ok {
			return nil, false
		}
		out = append(out, CoveragePackage{Name: name, Percent: percent, Kind: kind})
	}
	return out, true
}

// coveragePackagesProblem is the 400 message for an invalid breakdown, built from the same limits the validation uses.
func coveragePackagesProblem() string {
	return fmt.Sprintf(
		"パッケージ内訳は最大%d件、名前1〜%d文字、種別は %s / %s / %s、カバー率0〜100（小数第1位）で指定してください。",
		maxCoveragePackageCount, maxCoveragePackageName,
		CoveragePackageKindDirectory, CoveragePackageKindFile, CoveragePackageKindComponent,
	)
}

// withLegacyKinds fills the kind of stored lines saved before kinds existed (#287), which are directory breakdowns.
// It never returns nil so responses always carry an array.
func withLegacyKinds(packages []CoveragePackage) []CoveragePackage {
	if packages == nil {
		return []CoveragePackage{}
	}
	for i := range packages {
		if packages[i].Kind == "" {
			packages[i].Kind = CoveragePackageKindDirectory
		}
	}
	return packages
}
