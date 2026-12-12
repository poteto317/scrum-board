package kanban

import (
	"errors"
	"testing"
	"time"
)

func TestPlanRestore(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	cols := []Column{{ID: 1, Name: "Todo"}, {ID: 2, Name: "Doing"}, {ID: 3, Name: "Done"}, {ID: 4, Name: "Close"}}
	for _, tt := range []struct {
		name     string
		columnID int64
		target   int64
		want     *time.Time
	}{
		{"open column", 2, 2, nil},
		{"Done keeps the time", 3, 3, &past},
		{"Close keeps the time", 4, 4, &past},
		{"removed column goes to Todo", 99, 1, nil},
	} {
		target, got, err := planRestore(tt.columnID, &past, cols, now)
		if err != nil || target != tt.target || (got == nil) != (tt.want == nil) || (got != nil && !got.Equal(*tt.want)) {
			t.Errorf("%s: planRestore = %d, %v, %v, want %d, %v", tt.name, target, got, err, tt.target, tt.want)
		}
	}
	if _, _, err := planRestore(99, nil, []Column{{ID: 3, Name: "Done"}}, now); !errors.Is(err, ErrColumn) {
		t.Errorf("without Todo: err = %v, want ErrColumn", err)
	}
}
