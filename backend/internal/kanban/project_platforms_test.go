package kanban

import (
	"slices"
	"testing"
)

func TestNormalizeProjectPlatforms(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []string
		want []string // nil denotes a rejected list
	}{
		{"clear", []string{}, []string{}},
		{"subset", []string{"Mac", "Web"}, []string{"Web", "Mac"}},
		{"iPad only", []string{"iPadOS"}, []string{"iPadOS"}},
		{"Linux only", []string{"Linux"}, []string{"Linux"}},
		{"all", []string{"Linux", "Mac", "Windows", "iPadOS", "iOS", "Android", "Web"}, []string{"Web", "Android", "iOS", "iPadOS", "Windows", "Mac", "Linux"}},
		{"duplicate", []string{"Web", "Web"}, nil},
		{"unknown", []string{"Web", "FreeBSD"}, nil},
		{"wrong case", []string{"iPadOs"}, nil},
		{"case", []string{"IOS"}, nil},
		{"separator", []string{"Web,Mac"}, nil},
		{"empty name", []string{""}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := normalizeProjectPlatforms(tc.in)
			if ok != (tc.want != nil) || (ok && (got == nil || !slices.Equal(got, tc.want))) {
				t.Errorf("normalizeProjectPlatforms(%q) = %#v, %t, want %#v", tc.in, got, ok, tc.want)
			}
		})
	}
}
