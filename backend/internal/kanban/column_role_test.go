package kanban

import "testing"

func TestColumnRole(t *testing.T) {
	for _, tt := range []struct {
		name     string
		role     ColumnRole
		finished bool
	}{
		{"Done", ColumnRoleDone, true},
		{"Close", ColumnRoleClose, true},
		{"Todo", ColumnRoleOpen, false},
		{"Doing", ColumnRoleOpen, false},
		{"done", ColumnRoleOpen, false},
		{"CLOSE", ColumnRoleOpen, false},
		{" Done", ColumnRoleOpen, false},
		{"", ColumnRoleOpen, false},
	} {
		if got := columnRole(tt.name); got != tt.role || got.Finished() != tt.finished {
			t.Errorf("columnRole(%q) = %v (finished %v), want %v (finished %v)", tt.name, got, got.Finished(), tt.role, tt.finished)
		}
	}
}

func TestFinishedColumnCondition(t *testing.T) {
	want := "(BINARY c.name=BINARY 'Done' OR BINARY c.name=BINARY 'Close')"
	if finishedColumnCondition != want {
		t.Fatalf("finishedColumnCondition = %q, want %q", finishedColumnCondition, want)
	}
}
