package kanban

// sqlMeasure holds optional counters that integration tests set on their own MySQLRepository copy to
// count SQL statements in the reorder / compact / backlog hot paths (see L-1084). The zero value, which
// is what production uses, counts nothing, so no test touches shared state.
//
// reorder: lock → batch UPDATE statements inside ReorderItems (not listOrderedCards / history).
// compact: SELECT ids + CASE inside compactColumnPositions only (not UpdateItem body / history / response reads).
// backlog (ReorderBacklog): lockColumnRows → resolvedActive → plain position SELECT → CASE UPDATE → changed-cards read.
// A reorder that changes nothing stops after the position SELECT (3 statements); one that changes something runs 5.
// The attach* queries inside the changed-cards read are not counted separately.
type sqlMeasure struct {
	reorder, compact, backlog func()
}

// noteMeasured calls a counter when one is set.
func noteMeasured(counter func()) {
	if counter != nil {
		counter()
	}
}
