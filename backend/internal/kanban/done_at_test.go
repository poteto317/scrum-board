package kanban

import (
	"testing"
	"time"
)

func TestTransitionDoneAt(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tt := range []struct {
		name                     string
		doneAt                   *time.Time
		fromFinished, toFinished bool
		want                     *time.Time
	}{
		{"open to open", &past, false, false, nil},
		{"open to open without a time", nil, false, false, nil},
		{"open to finished", &past, false, true, &now},
		{"open to finished without a time", nil, false, true, &now},
		{"finished to finished keeps it", &past, true, true, &past},
		{"finished to finished keeps the missing time", nil, true, true, nil},
		{"finished to open", &past, true, false, nil},
		{"finished to open without a time", nil, true, false, nil},
	} {
		got := transitionDoneAt(tt.doneAt, tt.fromFinished, tt.toFinished, now)
		if (got == nil) != (tt.want == nil) || (got != nil && !got.Equal(*tt.want)) {
			t.Errorf("%s: transitionDoneAt = %v, want %v", tt.name, got, tt.want)
		}
	}
}
