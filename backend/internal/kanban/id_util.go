package kanban

import "slices"

// sortedUniqueIDs returns ids without duplicates, in ascending order. Sprint replacement locks rows in this
// order, so concurrent replacements lock alike; the batch reads use it so each id is read once and the chunk
// boundaries do not depend on the caller's order.
func sortedUniqueIDs(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}
