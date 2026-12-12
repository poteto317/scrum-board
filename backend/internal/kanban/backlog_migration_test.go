package kanban

import "testing"

func TestBacklogPositionsNeedBackfill(t *testing.T) {
	cases := []struct {
		name        string
		n, distinct int
		want        bool
	}{
		{"empty", 0, 0, false},
		{"single card", 1, 1, false},
		{"two cards same position", 2, 1, true},
		{"two cards distinct positions", 2, 2, false},
		{"many cards same position", 3, 1, true},
		{"many cards partly distinct", 3, 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := backlogPositionsNeedBackfill(tc.n, tc.distinct); got != tc.want {
				t.Fatalf("backlogPositionsNeedBackfill(%d, %d) = %v, want %v", tc.n, tc.distinct, got, tc.want)
			}
		})
	}
}
