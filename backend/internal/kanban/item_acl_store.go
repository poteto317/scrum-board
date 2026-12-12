package kanban

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// RelatedPeerKey identifies an item-kind related peer for a view check.
type RelatedPeerKey struct {
	ProjectID int64
	Number    int64
}

const relatedPeerBatchSize = 200

// ListACLEntriesForItems returns allowlists keyed by item id. It does not chunk: callers with more than
// relatedPeerBatchSize ids split them (see loadItemsWithACL).
func (r MySQLRepository) ListACLEntriesForItems(ctx context.Context, itemIDs []int64) (map[int64]ItemACL, error) {
	out := make(map[int64]ItemACL, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(itemIDs))
	args := make([]any, len(itemIDs))
	for i, id := range itemIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	q := `SELECT item_id, user_id, capability FROM item_acl_entries WHERE item_id IN (` + strings.Join(placeholders, ",") + `)`
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var itemID, userID int64
		var cap string
		if err := rows.Scan(&itemID, &userID, &cap); err != nil {
			return nil, err
		}
		acl := out[itemID]
		switch cap {
		case ACLCapabilityView:
			acl.ViewUserIDs = append(acl.ViewUserIDs, userID)
		case ACLCapabilityEdit:
			acl.EditUserIDs = append(acl.EditUserIDs, userID)
		}
		out[itemID] = acl
	}
	return out, rows.Err()
}

// GetItemACLByNumber loads the columns needed for CanView for one (project, number).
// It does not load description, solution, PR URLs, related items, or labels.
func (r MySQLRepository) GetItemACLByNumber(ctx context.Context, number, projectID int64) (Item, error) {
	const q = `SELECT c.id, n.item_number, n.project_id, c.view_access, c.edit_access, c.created_by_user_id
FROM items c JOIN item_numbers n ON n.item_id=c.id
WHERE c.deleted_at IS NULL AND n.project_id=? AND n.item_number=?`
	var it Item
	var created sql.NullInt64
	err := r.DB.QueryRowContext(ctx, q, projectID, number).Scan(
		&it.ID, &it.Number, &it.ProjectID, &it.ViewAccess, &it.EditAccess, &created,
	)
	if err == sql.ErrNoRows {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	if created.Valid {
		id := created.Int64
		it.CreatedByUserID = &id
	}
	if it.ViewAccess == "" {
		it.ViewAccess = ViewAccessOpen
	}
	if it.EditAccess == "" {
		it.EditAccess = EditAccessOpen
	}
	return it, nil
}

// sortedUniqueIDs returns ids without duplicates, in ascending order. Sprint replacement locks rows in this
// order, so concurrent replacements lock alike; the batch reads use it so each id is read once and the chunk
// boundaries do not depend on the caller's order.
func sortedUniqueIDs(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// itemACLReader is the two reads CanView needs for a set of items.
type itemACLReader interface {
	ListItemACLByIDs(ctx context.Context, ids []int64) (map[int64]Item, error)
	ListACLEntriesForItems(ctx context.Context, itemIDs []int64) (map[int64]ItemACL, error)
}

// loadItemsWithACL reads the CanView columns and the allowlists of ids, each id once. ListItemACLByIDs chunks
// itself; ListACLEntriesForItems does not, so it is called relatedPeerBatchSize ids at a time here.
// A failed read fails the whole load.
func loadItemsWithACL(ctx context.Context, repo itemACLReader, ids []int64) (map[int64]Item, map[int64]ItemACL, error) {
	ids = sortedUniqueIDs(ids)
	itemsByID, err := repo.ListItemACLByIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	aclByID := make(map[int64]ItemACL, len(ids))
	for start := 0; start < len(ids); start += relatedPeerBatchSize {
		entries, err := repo.ListACLEntriesForItems(ctx, ids[start:min(start+relatedPeerBatchSize, len(ids))])
		if err != nil {
			return nil, nil, err
		}
		maps.Copy(aclByID, entries)
	}
	return itemsByID, aclByID, nil
}

// ListItemACLByIDs loads CanView columns for living items by id (no description).
// Queries are chunked at relatedPeerBatchSize (same contract as ListRelatedPeersForView).
func (r MySQLRepository) ListItemACLByIDs(ctx context.Context, ids []int64) (map[int64]Item, error) {
	out := make(map[int64]Item, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for start := 0; start < len(ids); start += relatedPeerBatchSize {
		end := start + relatedPeerBatchSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}
		q := `SELECT id, view_access, edit_access, created_by_user_id
FROM items WHERE deleted_at IS NULL AND id IN (` + strings.Join(placeholders, ",") + `)`
		rows, err := r.DB.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var it Item
			var created sql.NullInt64
			if err := rows.Scan(&it.ID, &it.ViewAccess, &it.EditAccess, &created); err != nil {
				rows.Close()
				return nil, err
			}
			if created.Valid {
				id := created.Int64
				it.CreatedByUserID = &id
			}
			if it.ViewAccess == "" {
				it.ViewAccess = ViewAccessOpen
			}
			if it.EditAccess == "" {
				it.EditAccess = EditAccessOpen
			}
			out[it.ID] = it
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListRelatedPeersForView loads CanView columns for (project, number) keys.
// Deleted and unknown keys are omitted. Queries are chunked at relatedPeerBatchSize.
func (r MySQLRepository) ListRelatedPeersForView(ctx context.Context, keys []RelatedPeerKey) (map[RelatedPeerKey]Item, error) {
	out := make(map[RelatedPeerKey]Item)
	if len(keys) == 0 {
		return out, nil
	}
	for start := 0; start < len(keys); start += relatedPeerBatchSize {
		end := start + relatedPeerBatchSize
		if end > len(keys) {
			end = len(keys)
		}
		chunk := keys[start:end]
		placeholders := make([]string, len(chunk))
		args := make([]any, 0, len(chunk)*2)
		for i, k := range chunk {
			placeholders[i] = "(?,?)"
			args = append(args, k.ProjectID, k.Number)
		}
		q := `SELECT c.id, n.item_number, n.project_id, c.view_access, c.edit_access, c.created_by_user_id
FROM items c JOIN item_numbers n ON n.item_id=c.id
WHERE c.deleted_at IS NULL AND (n.project_id, n.item_number) IN (` + strings.Join(placeholders, ",") + `)`
		rows, err := r.DB.QueryContext(ctx, q, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var it Item
			var created sql.NullInt64
			if err := rows.Scan(&it.ID, &it.Number, &it.ProjectID, &it.ViewAccess, &it.EditAccess, &created); err != nil {
				rows.Close()
				return nil, err
			}
			if created.Valid {
				id := created.Int64
				it.CreatedByUserID = &id
			}
			out[RelatedPeerKey{ProjectID: it.ProjectID, Number: it.Number}] = it
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return out, nil
}

// ReplaceItemACL replaces policy columns and allowlist entries in one transaction.
func (r MySQLRepository) ReplaceItemACL(ctx context.Context, id int64, viewAccess, editAccess string, viewIDs, editIDs []int64) (Item, error) {
	if err := ValidateViewAccess(viewAccess); err != nil {
		return Item{}, ErrInvalidACL
	}
	if err := ValidateEditAccess(editAccess); err != nil {
		return Item{}, ErrInvalidACL
	}
	viewIDs = dedupeIDs(viewIDs)
	editIDs = dedupeIDs(editIDs)
	// edit implies view in stored entries
	viewSet := map[int64]struct{}{}
	for _, id := range viewIDs {
		viewSet[id] = struct{}{}
	}
	for _, id := range editIDs {
		if _, ok := viewSet[id]; !ok {
			viewIDs = append(viewIDs, id)
			viewSet[id] = struct{}{}
		}
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer func() { _ = tx.Rollback() }()

	viewAccess = NormalizeViewAccess(viewAccess)
	editAccess = NormalizeEditAccess(editAccess)
	res, err := tx.ExecContext(ctx, `UPDATE items SET view_access=?, edit_access=? WHERE id=? AND deleted_at IS NULL AND archived_at IS NULL`,
		viewAccess, editAccess, id)
	if err != nil {
		return Item{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Item{}, err
	}
	if n == 0 {
		return Item{}, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM item_acl_entries WHERE item_id=?`, id); err != nil {
		return Item{}, err
	}
	for _, uid := range viewIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO item_acl_entries(item_id,user_id,capability) VALUES(?,?,?)`,
			id, uid, ACLCapabilityView); err != nil {
			return Item{}, dbError(err)
		}
	}
	for _, uid := range editIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO item_acl_entries(item_id,user_id,capability) VALUES(?,?,?)`,
			id, uid, ACLCapabilityEdit); err != nil {
			return Item{}, dbError(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Item{}, err
	}
	item, err := r.GetItem(ctx, id)
	if err != nil {
		return Item{}, err
	}
	aclMap, err := r.ListACLEntriesForItems(ctx, []int64{id})
	if err != nil {
		return Item{}, err
	}
	acl := aclMap[id]
	if acl.ViewUserIDs == nil {
		acl.ViewUserIDs = []int64{}
	}
	if acl.EditUserIDs == nil {
		acl.EditUserIDs = []int64{}
	}
	item.ACL = &acl
	return item, nil
}

func dedupeIDs(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func copyItemACL(acl ItemACL) ItemACL {
	if acl.ViewUserIDs == nil {
		acl.ViewUserIDs = []int64{}
	}
	if acl.EditUserIDs == nil {
		acl.EditUserIDs = []int64{}
	}
	return acl
}

func attachACLState(items []Item, entries map[int64]ItemACL) {
	for i := range items {
		// Keep on item for evaluation only; callers strip before reply unless manage.
		cp := copyItemACL(entries[items[i].ID])
		items[i].ACL = &cp
	}
}

func filterVisibleItems(items []Item, user *User) []Item {
	out := make([]Item, 0, len(items))
	for _, it := range items {
		st := aclStateFromItem(it)
		if CanView(st, user) {
			it.ACL = nil // never on list responses
			out = append(out, it)
		}
	}
	return out
}

func ensureUsersExist(ctx context.Context, r Repository, ids []int64) error {
	for _, id := range ids {
		if _, err := r.GetUser(ctx, id); err != nil {
			return fmt.Errorf("%w: user %d", ErrInvalidACL, id)
		}
	}
	return nil
}
