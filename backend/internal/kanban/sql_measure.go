package kanban

// sqlMeasure holds optional counters that integration tests set on their own MySQLRepository copy to
// count SQL statements in the reorder / compact / backlog hot paths (see L-1084). The zero value, which
// is what production uses, counts nothing, so no test touches shared state.
//
// reorder: lock → batch UPDATE statements inside ReorderItems (not listOrderedCards / history).
// compact: SELECT ids + CASE inside compactColumnPositions only (not UpdateItem body / history / response reads).
// backlog: lockColumnRows → resolvedActive → lockProjectCards → current-value SELECT → CASE
// (listBacklogCards excluded).
type sqlMeasure struct {
	reorder, compact, backlog func()
}

// noteMeasured calls a counter when one is set.
func noteMeasured(counter func()) {
	if counter != nil {
		counter()
	}
}
