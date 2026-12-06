package kanban

import (
	"strings"
	"testing"
)

func TestNormalizeCoveragePackages(t *testing.T) {
	got, ok := NormalizeCoveragePackages(nil)
	if !ok || len(got) != 0 {
		t.Fatalf("nil -> %#v ok=%v", got, ok)
	}
	got, ok = NormalizeCoveragePackages([]CoveragePackageInput{
		{Name: "  pkg/a  ", Percent: 12.34},
		{Name: "pkg/b", Percent: 100},
	})
	if !ok || len(got) != 2 || got[0].Name != "pkg/a" || got[0].Percent != 12.3 {
		t.Fatalf("got %#v", got)
	}
	if got[0].Kind != CoveragePackageKindDirectory || got[1].Kind != CoveragePackageKindDirectory {
		t.Fatalf("omitted kind should be directory: %#v", got)
	}
	if _, ok = NormalizeCoveragePackages([]CoveragePackageInput{{Name: "", Percent: 1}}); ok {
		t.Fatal("empty name")
	}
	atMax := make([]CoveragePackageInput, maxCoveragePackageCount)
	for i := range atMax {
		atMax[i] = CoveragePackageInput{Name: "p", Percent: 1}
	}
	if got, ok = NormalizeCoveragePackages(atMax); !ok || len(got) != 500 {
		t.Fatalf("500 entries ok=%v len=%d", ok, len(got))
	}
	tooMany := append(atMax, CoveragePackageInput{Name: "p", Percent: 1})
	if _, ok = NormalizeCoveragePackages(tooMany); ok {
		t.Fatal("too many")
	}
}

func TestNormalizeCoveragePackageKind(t *testing.T) {
	str := func(s string) *string { return &s }
	for _, c := range []struct {
		in   *string
		want string
		ok   bool
	}{
		{nil, CoveragePackageKindDirectory, true},
		{str("directory"), CoveragePackageKindDirectory, true},
		{str("file"), CoveragePackageKindFile, true},
		{str(" component "), CoveragePackageKindComponent, true},
		{str(""), "", false},
		{str("  "), "", false},
		{str("File"), "", false},
		{str("dir"), "", false},
	} {
		got, ok := NormalizeCoveragePackageKind(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("kind %v -> %q ok=%v want %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if _, ok := NormalizeCoveragePackages([]CoveragePackageInput{{Name: "a", Percent: 1, Kind: str("")}}); ok {
		t.Fatal("empty kind must be rejected")
	}
}

func TestCoveragePackagesProblemNamesTheLimits(t *testing.T) {
	msg := coveragePackagesProblem()
	for _, want := range []string{
		"最大500件", "1〜200文字",
		CoveragePackageKindDirectory, CoveragePackageKindFile, CoveragePackageKindComponent,
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message %q lacks %q", msg, want)
		}
	}
}

func TestWithLegacyKinds(t *testing.T) {
	if got := withLegacyKinds(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil -> %#v", got)
	}
	got := withLegacyKinds([]CoveragePackage{
		{Name: "a", Kind: ""},
		{Name: "b", Kind: CoveragePackageKindFile},
		{Name: "c", Kind: CoveragePackageKindComponent},
	})
	if got[0].Kind != CoveragePackageKindDirectory || got[1].Kind != CoveragePackageKindFile ||
		got[2].Kind != CoveragePackageKindComponent {
		t.Fatalf("%#v", got)
	}
}
