package kanban

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildBacklogReorderBatchSQL(t *testing.T) {
	rows := []backlogPositionAssign{{ID: 5, Position: 0}, {ID: 7, Position: 1}}
	q, args := buildBacklogReorderBatchSQL(rows)
	if !strings.Contains(q, "backlog_position=CASE id") || !strings.Contains(q, "updated_at=updated_at") {
		t.Fatalf("query=%q", q)
	}
	if len(args) != 6 {
		t.Fatalf("args len=%d want 6: %v", len(args), args)
	}
}

func TestChangedBacklogAssignments(t *testing.T) {
	current := map[int64]int{5: 0, 7: 1}
	got := changedBacklogAssignments(current, []int64{7, 5})
	if len(got) != 2 || got[0].ID != 7 || got[0].Position != 0 || got[1].ID != 5 || got[1].Position != 1 {
		t.Fatalf("got=%v", got)
	}
	if len(changedBacklogAssignments(current, []int64{5, 7})) != 0 {
		t.Fatal("unchanged order should yield empty")
	}
	missing := changedBacklogAssignments(current, []int64{5, 99})
	if len(missing) != 1 || missing[0].ID != 99 || missing[0].Position != 1 {
		t.Fatalf("missing id: %v", missing)
	}
}

func TestSortAssignmentsByID(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []backlogPositionAssign
		want []int64
	}{
		{"request order is descending", []backlogPositionAssign{{ID: 9, Position: 0}, {ID: 5, Position: 1}, {ID: 7, Position: 2}}, []int64{5, 7, 9}},
		{"already ascending", []backlogPositionAssign{{ID: 1, Position: 3}, {ID: 2, Position: 0}}, []int64{1, 2}},
		{"empty", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sortAssignmentsByID(tc.in)
			if len(got) != len(tc.want) {
				t.Fatalf("got=%v", got)
			}
			for i, id := range tc.want {
				if got[i].ID != id {
					t.Fatalf("got=%v want ids %v", got, tc.want)
				}
			}
		})
	}
	// Positions stay attached to their ids.
	got := sortAssignmentsByID([]backlogPositionAssign{{ID: 9, Position: 0}, {ID: 5, Position: 1}})
	if got[0] != (backlogPositionAssign{ID: 5, Position: 1}) || got[1] != (backlogPositionAssign{ID: 9, Position: 0}) {
		t.Fatalf("positions detached from ids: %v", got)
	}
}

func TestPlanBacklogReorder(t *testing.T) {
	current := map[int64]int{5: 0, 7: 1, 9: 2}
	plan, err := planBacklogReorder(current, []int64{9, 7, 5})
	if err != nil {
		t.Fatal(err)
	}
	// Only 5 and 9 move; the plan is ascending by id regardless of request order.
	if len(plan) != 2 || plan[0] != (backlogPositionAssign{ID: 5, Position: 2}) || plan[1] != (backlogPositionAssign{ID: 9, Position: 0}) {
		t.Fatalf("plan=%v", plan)
	}
	if plan, err = planBacklogReorder(current, []int64{5, 7, 9}); err != nil || len(plan) != 0 {
		t.Fatalf("unchanged order: plan=%v err=%v", plan, err)
	}
	for _, bad := range [][]int64{{5, 7}, {5, 7, 9, 11}, {5, 7, 11}} {
		if _, err = planBacklogReorder(current, bad); !errors.Is(err, ErrBacklogMismatch) {
			t.Fatalf("bad=%v err=%v want ErrBacklogMismatch", bad, err)
		}
	}
	if got := assignmentIDs([]backlogPositionAssign{{ID: 3}, {ID: 4}}); len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("assignmentIDs=%v", got)
	}
}
