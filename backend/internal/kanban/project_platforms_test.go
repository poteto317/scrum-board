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
		{"all", []string{"Mac", "Windows", "iOS", "Android", "Web"}, []string{"Web", "Android", "iOS", "Windows", "Mac"}},
		{"duplicate", []string{"Web", "Web"}, nil},
		{"unknown", []string{"Web", "Linux"}, nil},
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
