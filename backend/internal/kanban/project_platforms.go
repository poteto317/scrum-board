package kanban

import "slices"

// normalizeProjectPlatforms returns the display order. Each supported name can
// match only once, so an unknown or duplicate entry shortens the result.
func normalizeProjectPlatforms(values []string) ([]string, bool) {
	choices := [...]string{"Web", "Android", "iOS", "iPadOS", "Windows", "Mac", "Linux"}
	if len(values) > len(choices) {
		return nil, false
	}
	ordered := make([]string, 0, len(values))
	for _, name := range choices {
		if slices.Contains(values, name) {
			ordered = append(ordered, name)
		}
	}
	return ordered, len(ordered) == len(values)
}
