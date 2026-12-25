package kanban

// The names that give a column its role. Names are matched exactly, case-sensitively.
const (
	doneColumnName  = "Done"
	closeColumnName = "Close"
)

// ColumnRole says what a column means to the items in it.
type ColumnRole int

const (
	ColumnRoleOpen ColumnRole = iota
	ColumnRoleDone
	ColumnRoleClose
)

func columnRole(name string) ColumnRole {
	switch name {
	case doneColumnName:
		return ColumnRoleDone
	case closeColumnName:
		return ColumnRoleClose
	default:
		return ColumnRoleOpen
	}
}

func (c Column) role() ColumnRole { return columnRole(c.Name) }

// Finished reports whether items in the column count as finished: they get a done_at time and are
// archived archiveAfterDone after it (in Done also beyond doneColumnLimit items). Roadmap and sprint
// count only ColumnRoleDone.
func (r ColumnRole) Finished() bool { return r == ColumnRoleDone || r == ColumnRoleClose }

// doneColumnCondition is the SQL form of ColumnRoleDone, and finishedColumnCondition that of Finished,
// for a board_columns row aliased c. They are built from constants only; no input reaches them.
const doneColumnCondition = "BINARY c.name=BINARY '" + doneColumnName + "'"
const finishedColumnCondition = "(" + doneColumnCondition + " OR BINARY c.name=BINARY '" + closeColumnName + "')"
