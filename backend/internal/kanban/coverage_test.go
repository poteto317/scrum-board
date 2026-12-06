package kanban

import (
	"database/sql"
	"testing"
)

func TestNormalizeCoverageFields(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want float64
		ok   bool
	}{
		{0, 0, true},
		{100, 100, true},
		{88.54, 88.5, true},
		{88.55, 88.6, true},
		{-0.1, 0, false},
		{100.1, 0, false},
	} {
		got, ok := NormalizeCoveragePercent(c.in)
		if ok != c.ok || (c.ok && got != c.want) {
			t.Fatalf("percent %v -> %v ok=%v want %v", c.in, got, ok, c.want)
		}
	}
	branch, ok := NormalizeCoverageBranch("  main  ")
	if !ok || branch != "main" {
		t.Fatalf("branch %q ok=%v", branch, ok)
	}
	if _, ok = NormalizeCoverageBranch(""); ok {
		t.Fatal("empty branch")
	}
	sha, ok := NormalizeCoverageCommitSha(" deadbeef ")
	if !ok || sha != "deadbeef" {
		t.Fatalf("sha %q", sha)
	}
}

func TestCoveragePackagesJSONRoundTrip(t *testing.T) {
	encoded, err := encodeCoveragePackagesJSON([]CoveragePackage{{Name: "a/b", Percent: 12.3, Kind: CoveragePackageKindFile}})
	if err != nil {
		t.Fatal(err)
	}
	s, ok := encoded.(string)
	if !ok || s == "" {
		t.Fatalf("encoded %#v", encoded)
	}
	got, err := decodeCoveragePackagesJSON(sqlNullString(s))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "a/b" || got[0].Percent != 12.3 || got[0].Kind != CoveragePackageKindFile {
		t.Fatalf("%#v", got)
	}
	// #287 rows have no kind and must read back as directory.
	legacy, err := decodeCoveragePackagesJSON(sqlNullString(`[{"name":"a/b","percent":12.3}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(legacy) != 1 || legacy[0].Kind != CoveragePackageKindDirectory {
		t.Fatalf("legacy %#v", legacy)
	}
	empty, err := encodeCoveragePackagesJSON(nil)
	if err != nil || empty != nil {
		t.Fatalf("empty %#v err=%v", empty, err)
	}
}

func sqlNullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: true}
}
