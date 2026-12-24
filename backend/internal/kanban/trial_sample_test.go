package kanban

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTrialSampleData(t *testing.T) {
	if len(trialItems) != 12 || trialItems[0].title != "はじめに: このボードの使い方" {
		t.Errorf("%d items, first %q", len(trialItems), trialItems[0].title)
	}
	var labels []string
	for _, l := range trialLabels {
		if _, ok := NormalizeLabelColor(l.Color); !ok || slices.Contains(labels, l.Name) {
			t.Errorf("label %+v", l)
		}
		labels = append(labels, l.Name)
	}
	columns, comments, inSprint, favorites, mine, due, all := map[string]int{}, 0, 0, 0, 0, 0, ""
	for _, it := range trialItems {
		columns[it.column]++
		comments += len(it.comments)
		if it.inSprint {
			inSprint++
		}
		if it.favorite {
			favorites++
		}
		if it.mine {
			mine++
		}
		if it.dueInDays != nil {
			due++
		}
		if _, err := normalizeRecurringTitle(it.title); err != nil { // the same limit as an item's
			t.Errorf("title %q: %v", it.title, err)
		}
		if n := utf8.RuneCountInString(it.description); n == 0 || n > 10000 {
			t.Errorf("%s: description of %d characters", it.title, n)
		}
		for _, l := range it.labels {
			if !slices.Contains(labels, l) {
				t.Errorf("%s: unknown label %s", it.title, l)
			}
		}
		all += it.title + "\n" + it.description + "\n" + strings.Join(it.comments, "\n") + "\n"
	}
	// The first item tells the limits.
	for _, limit := range []string{fmt.Sprintf("（%d回まで）", trialAILimit), fmt.Sprintf("始めてから%d時間", int(trialLifetime.Hours()))} {
		if !strings.Contains(trialItems[0].description, limit) {
			t.Errorf("the first item does not say %q", limit)
		}
	}
	for _, name := range defaultColumnNames {
		if columns[name] == 0 {
			t.Errorf("no item in %s", name)
		}
	}
	if len(columns) != len(defaultColumnNames) || comments != 3 || inSprint != 6 || favorites == 0 || mine == 0 || due == 0 {
		t.Errorf("columns %v, %d comments, %d in the sprint, %d favorites, %d assigned, %d due", columns, comments, inSprint, favorites, mine, due)
	}
	for _, part := range []string{"\n## ", "\n- [ ] ", "\n- [x] ", "\n- "} {
		if !strings.Contains(all, part) {
			t.Errorf("nothing shows %q", part)
		}
	}
	if strings.Contains(strings.ToLower(all+trialSprintName+trialSprintGoal), "http") {
		t.Error("the sample names a URL")
	}
}
