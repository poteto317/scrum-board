package kanban

import "testing"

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
