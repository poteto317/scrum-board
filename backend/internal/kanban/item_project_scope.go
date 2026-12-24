package kanban

func relatedWithinScope(pid int64, links []RelatedItem) bool {
	for _, link := range links {
		if pid != 0 && link.Kind == relatedKindItem && link.ProjectID != pid {
			return false
		}
	}
	return true
}

// Read the parent scope in the same snapshot as the child. A card may have
// moved since its number and permissions were resolved by the handler.
const childProjectPredicate = " AND (? = 0 OR EXISTS (SELECT 1 FROM items parent WHERE parent.id=item_id AND parent.project_id=?))"
