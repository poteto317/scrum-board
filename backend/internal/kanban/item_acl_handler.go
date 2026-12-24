package kanban

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sort"
)

func (h handler) loadItemACLState(ctx context.Context, item Item) (ItemACLState, error) {
	return loadItemACLStateFrom(ctx, h.repo, item)
}

// loadItemACLStateFrom is the item's access state, with the allowlists read from repo only
// when the item is restricted. The project chat's tools use it too (they have no handler).
func loadItemACLStateFrom(ctx context.Context, repo Repository, item Item) (ItemACLState, error) {
	st := aclStateFromItem(item)
	if !itemAccessRestricted(item.ViewAccess, item.EditAccess) {
		return st, nil
	}
	m, err := repo.ListACLEntriesForItems(ctx, []int64{item.ID})
	if err != nil {
		return st, err
	}
	acl := m[item.ID]
	st.ViewUserIDs = acl.ViewUserIDs
	st.EditUserIDs = acl.EditUserIDs
	return st, nil
}

func requestUserPtr(r *http.Request) *User {
	if u, ok := CurrentUser(r.Context()); ok {
		return &u
	}
	return nil
}

func (h handler) enrichItemForReply(ctx context.Context, item *Item, user *User) error {
	if pid := scopedProjectID(ctx); pid != 0 && item.ProjectID != pid {
		return ErrNotFound
	}
	st, err := h.loadItemACLState(ctx, *item)
	if err != nil {
		return err
	}
	applyViewerACLFlags(item, st, user)
	return h.filterRelatedItemsForViewer(ctx, item, user)
}

func (h handler) filterRelatedItemsForViewer(ctx context.Context, item *Item, user *User) error {
	items := []Item{*item}
	if err := h.filterRelatedItemsForViewerBatch(ctx, items, user); err != nil {
		return err
	}
	item.RelatedItems = items[0].RelatedItems
	return nil
}

// applyViewerACLFlags sets canEdit/canManage and manage-only acl on the item copy.
func applyViewerACLFlags(item *Item, st ItemACLState, user *User) {
	item.ViewerCanEdit = CanEdit(st, user)
	item.ViewerCanManage = CanManage(st, user)
	item.ACL = nil
	if !item.ViewerCanManage {
		return
	}
	acl := ItemACL{ViewUserIDs: st.ViewUserIDs, EditUserIDs: st.EditUserIDs}
	if acl.ViewUserIDs == nil {
		acl.ViewUserIDs = []int64{}
	}
	if acl.EditUserIDs == nil {
		acl.EditUserIDs = []int64{}
	}
	item.ACL = &acl
}

// hiddenByProject answers 404, as for an unknown id, when user may not use the project of item.
func hiddenByProject(w http.ResponseWriter, item Item, user *User) bool {
	if user == nil || user.canAccessProject(item.ProjectID) {
		return false
	}
	fail(w, ErrNotFound)
	return true
}

func (h handler) requireView(w http.ResponseWriter, r *http.Request, item Item) (ItemACLState, *User, bool) {
	if pid := scopedProjectID(r.Context()); pid != 0 && item.ProjectID != pid {
		reply(w, 403, map[string]string{"message": msgForbidden})
		return ItemACLState{}, nil, false
	}
	userPtr := requestUserPtr(r)
	if hiddenByProject(w, item, userPtr) {
		return ItemACLState{}, userPtr, false
	}
	st, err := h.loadItemACLState(r.Context(), item)
	if err != nil {
		fail(w, err)
		return st, userPtr, false
	}
	if !CanView(st, userPtr) {
		if userPtr == nil {
			reply(w, 401, map[string]string{"message": msgLoginRequired})
		} else {
			reply(w, 403, map[string]string{"message": msgViewForbidden})
		}
		return st, userPtr, false
	}
	return st, userPtr, true
}

func (h handler) requireEdit(w http.ResponseWriter, r *http.Request, item Item) (*User, bool) {
	st, userPtr, ok := h.requireView(w, r, item)
	if !ok {
		return nil, false
	}
	if !CanEdit(st, userPtr) {
		reply(w, 403, map[string]string{"message": msgEditForbidden})
		return nil, false
	}
	return userPtr, true
}

// replyIfCannotEdit writes 401/403 when view/edit fails. Shared by requireEdit and requireEditOnLoadedItems.
func replyIfCannotEdit(w http.ResponseWriter, st ItemACLState, userPtr *User) bool {
	if !CanView(st, userPtr) {
		if userPtr == nil {
			reply(w, 401, map[string]string{"message": msgLoginRequired})
		} else {
			reply(w, 403, map[string]string{"message": msgViewForbidden})
		}
		return false
	}
	if !CanEdit(st, userPtr) {
		reply(w, 403, map[string]string{"message": msgEditForbidden})
		return false
	}
	return true
}

func (h handler) requireActiveEdit(w http.ResponseWriter, r *http.Request, item Item) (*User, bool) {
	user, ok := h.requireEdit(w, r, item)
	if !ok {
		return nil, false
	}
	if item.ArchivedAt != nil {
		reply(w, http.StatusConflict, map[string]string{"message": "アーカイブを解除してから変更してください。"})
		return nil, false
	}
	return user, true
}

func (h handler) requireManage(w http.ResponseWriter, r *http.Request, item Item) (*User, bool) {
	user, ok := requireUser(w, r)
	if !ok || hiddenByProject(w, item, &user) {
		return nil, false
	}
	st, err := h.loadItemACLState(r.Context(), item)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	if !CanManage(st, &user) {
		reply(w, 403, map[string]string{"message": msgForbidden})
		return nil, false
	}
	return &user, true
}

func (h handler) requireActiveManage(w http.ResponseWriter, r *http.Request, item Item) (*User, bool) {
	user, ok := h.requireManage(w, r, item)
	if !ok {
		return nil, false
	}
	if item.ArchivedAt != nil {
		reply(w, http.StatusConflict, map[string]string{"message": "アーカイブを解除してから変更してください。"})
		return nil, false
	}
	return user, true
}

func itemAccessRestricted(view, edit string) bool {
	return view == ViewAccessRestricted || edit == EditAccessRestricted
}

func (h handler) filterBoardItems(ctx context.Context, items []Item, user *User) ([]Item, error) {
	ids := make([]int64, 0, len(items))
	need := false
	for _, it := range items {
		if itemAccessRestricted(it.ViewAccess, it.EditAccess) {
			need = true
		}
		ids = append(ids, it.ID)
	}
	if need {
		entries, err := h.repo.ListACLEntriesForItems(ctx, ids)
		if err != nil {
			return nil, err
		}
		attachACLState(items, entries)
	}
	visible := filterVisibleItems(items, user)
	if err := h.filterRelatedItemsForViewerBatch(ctx, visible, user); err != nil {
		return nil, err
	}
	return visible, nil
}

func collectRelatedPeerKeys(items []Item) []RelatedPeerKey {
	seen := map[RelatedPeerKey]struct{}{}
	var keys []RelatedPeerKey
	for i := range items {
		for _, rel := range items[i].RelatedItems {
			if rel.Kind != relatedKindItem {
				continue
			}
			key := RelatedPeerKey{ProjectID: rel.ProjectID, Number: rel.Number}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	return keys
}

// loadRelatedPeersForView loads the living peers with what CanView takes.
func (h handler) loadRelatedPeersForView(ctx context.Context, keys []RelatedPeerKey) (map[RelatedPeerKey]Item, error) {
	peers, err := h.loadRelatedPeersWithTrash(ctx, keys)
	maps.DeleteFunc(peers, func(_ RelatedPeerKey, peer Item) bool { return peer.DeletedAt != nil })
	return peers, err
}

func (h handler) loadRelatedPeersWithTrash(ctx context.Context, keys []RelatedPeerKey) (map[RelatedPeerKey]Item, error) {
	peers, err := h.repo.ListRelatedPeersForView(ctx, keys)
	if err != nil {
		return nil, err
	}
	var restricted []int64
	for _, peer := range peers {
		if itemAccessRestricted(peer.ViewAccess, peer.EditAccess) {
			restricted = append(restricted, peer.ID)
		}
	}
	if len(restricted) == 0 {
		return peers, nil
	}
	entries, err := h.repo.ListACLEntriesForItems(ctx, restricted)
	if err != nil {
		return nil, err
	}
	for key, peer := range peers {
		acl, ok := entries[peer.ID]
		if !ok {
			continue
		}
		cp := copyItemACL(acl)
		peer.ACL = &cp
		peers[key] = peer
	}
	return peers, nil
}

func visibleRelatedItems(rels []RelatedItem, peers map[RelatedPeerKey]Item, user *User) []RelatedItem {
	out := make([]RelatedItem, 0, len(rels))
	for _, rel := range rels {
		if rel.Kind != relatedKindItem {
			out = append(out, rel)
			continue
		}
		peer, ok := peers[RelatedPeerKey{ProjectID: rel.ProjectID, Number: rel.Number}]
		if !ok {
			continue
		}
		if CanView(aclStateFromItem(peer), user) {
			out = append(out, rel)
		}
	}
	return out
}

// filterRelatedItemsForViewerBatch drops item-kind related peers the viewer cannot see.
// Peers are loaded once (chunked) for the whole slice. On error the caller must discard items.
func (h handler) filterRelatedItemsForViewerBatch(ctx context.Context, items []Item, user *User) error {
	return filterRelatedItemsByPeers(ctx, items, user, h.loadRelatedPeersForView)
}

func filterRelatedItemsByPeers(ctx context.Context, items []Item, user *User, load func(context.Context, []RelatedPeerKey) (map[RelatedPeerKey]Item, error)) error {
	keys := collectRelatedPeerKeys(items)
	if pid := scopedProjectID(ctx); pid != 0 {
		keys = slices.DeleteFunc(keys, func(key RelatedPeerKey) bool { return key.ProjectID != pid })
	}
	peers, err := load(ctx, keys)
	if err != nil {
		return err
	}
	for i := range items {
		if len(items[i].RelatedItems) == 0 {
			continue
		}
		items[i].RelatedItems = visibleRelatedItems(items[i].RelatedItems, peers, user)
	}
	return nil
}

// requireEditOnRelatedPeerDiff rejects the request when any added or removed
// item-kind peer is not editable. Always uses msgEditForbidden (not requireEdit).
func (h handler) requireEditOnRelatedPeerDiff(w http.ResponseWriter, r *http.Request, before, after []RelatedItem) bool {
	pid := scopedProjectID(r.Context())
	if !relatedWithinScope(pid, before) || !relatedWithinScope(pid, after) {
		reply(w, 403, map[string]string{"message": msgEditForbidden})
		return false
	}
	userPtr := requestUserPtr(r)
	if userPtr == nil {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return false
	}
	for _, rel := range relatedItemPeersDiff(before, after) {
		peer, err := h.repo.GetItemByNumber(r.Context(), rel.Number, rel.ProjectID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			fail(w, err)
			return false
		}
		st, err := h.loadItemACLState(r.Context(), peer)
		if err != nil {
			fail(w, err)
			return false
		}
		if !CanEdit(st, userPtr) {
			reply(w, 403, map[string]string{"message": msgEditForbidden})
			return false
		}
	}
	return true
}

type itemACLPatch struct {
	ViewAccess  string  `json:"viewAccess"`
	EditAccess  string  `json:"editAccess"`
	ViewUserIDs []int64 `json:"viewUserIds"`
	EditUserIDs []int64 `json:"editUserIds"`
}

func (h handler) patchItemACL(w http.ResponseWriter, r *http.Request) {
	n, ok := id(w, r)
	if !ok {
		return
	}
	item, err := h.repo.GetItem(r.Context(), n)
	if err != nil {
		fail(w, err)
		return
	}
	manager, ok := h.requireActiveManage(w, r, item)
	if !ok {
		return
	}
	var in itemACLPatch
	if !decode(w, r, &in) {
		return
	}
	if in.ViewUserIDs == nil {
		in.ViewUserIDs = []int64{}
	}
	if in.EditUserIDs == nil {
		in.EditUserIDs = []int64{}
	}
	all := append(append([]int64{}, in.ViewUserIDs...), in.EditUserIDs...)
	allowed, err := h.aclCandidates(r.Context(), item, manager)
	if err != nil {
		fail(w, err)
		return
	}
	if slices.ContainsFunc(all, func(id int64) bool { _, ok := allowed[id]; return !ok }) {
		reply(w, 400, map[string]string{"message": msgACLInvalid})
		return
	}
	updated, err := h.repo.ReplaceItemACL(r.Context(), n, in.ViewAccess, in.EditAccess, in.ViewUserIDs, in.EditUserIDs)
	if err != nil {
		if err == ErrInvalidACL {
			reply(w, 400, map[string]string{"message": msgACLInvalid})
			return
		}
		fail(w, err)
		return
	}
	// Persist succeeded: audit before reply enrichment (enrich failure must not hide the ACL change).
	// Counts come from normalized ACL after ReplaceItemACL (dedupe / edit→view merge), not raw request lens.
	viewCount, editCount := 0, 0
	if updated.ACL != nil {
		viewCount, editCount = len(updated.ACL.ViewUserIDs), len(updated.ACL.EditUserIDs)
	}
	auditItemACLUpdate(manager.ID, updated.ID, clientIP(r), updated.ViewAccess, updated.EditAccess, viewCount, editCount)
	if err := h.enrichItemForReply(r.Context(), &updated, manager); err != nil {
		fail(w, err)
		return
	}
	attachPRTitles(r.Context(), h.prTitleResolver, &updated)
	reply(w, 200, updated)
}

// aclCandidates are the users manager may name in the access lists of item: those manager can see,
// and those already on the lists, whom manager may no longer see but must be able to leave there.
func (h handler) aclCandidates(ctx context.Context, item Item, manager *User) (map[int64]struct{}, error) {
	users, err := h.visibleUsers(ctx, *manager)
	if err != nil {
		return nil, err
	}
	entries, err := h.repo.ListACLEntriesForItems(ctx, []int64{item.ID})
	if err != nil {
		return nil, err
	}
	ids := make(map[int64]struct{}, len(users))
	for _, u := range users {
		ids[u.ID] = struct{}{}
	}
	for _, id := range slices.Concat(entries[item.ID].ViewUserIDs, entries[item.ID].EditUserIDs) {
		ids[id] = struct{}{}
	}
	return ids, nil
}

// mergeHiddenIntoOrder keeps !CanView cards in their old slots while applying the visible reorder.
func mergeHiddenIntoOrder(oldOrder, visibleOrder []int64, hidden map[int64]struct{}) []int64 {
	out := make([]int64, 0, len(oldOrder))
	vi := 0
	for _, id := range oldOrder {
		if _, isHidden := hidden[id]; isHidden {
			out = append(out, id)
			continue
		}
		if vi < len(visibleOrder) {
			out = append(out, visibleOrder[vi])
			vi++
		}
	}
	for vi < len(visibleOrder) {
		out = append(out, visibleOrder[vi])
		vi++
	}
	return out
}

func (h handler) expandItemOrdersWithHidden(ctx context.Context, orders []ItemColumnOrder, user *User) ([]ItemColumnOrder, []int64, map[int64]Item, error) {
	board, err := h.repo.Board(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	entries, err := h.repo.ListACLEntriesForItems(ctx, itemIDsOf(board.Items))
	if err != nil {
		return nil, nil, nil, err
	}
	attachACLState(board.Items, entries)
	byID := make(map[int64]Item, len(board.Items))
	byCol := map[int64][]int64{}
	hidden := map[int64]struct{}{}
	for _, it := range board.Items {
		byID[it.ID] = it
		byCol[it.ColumnID] = append(byCol[it.ColumnID], it.ID)
		if !CanView(aclStateFromItem(it), user) {
			hidden[it.ID] = struct{}{}
		}
	}
	for col, ids := range byCol {
		sort.SliceStable(ids, func(i, j int) bool {
			a, b := byID[ids[i]], byID[ids[j]]
			if a.Position != b.Position {
				return a.Position < b.Position
			}
			return a.ID < b.ID
		})
		byCol[col] = ids
	}
	// Stable column order within byCol.
	submittedIDs := make([]int64, 0)
	expanded := make([]ItemColumnOrder, 0, len(orders))
	for _, order := range orders {
		submittedIDs = append(submittedIDs, order.ItemIDs...)
		old := byCol[order.ColumnID]
		merged := mergeHiddenIntoOrder(old, order.ItemIDs, hidden)
		cp := order
		cp.ItemIDs = merged
		if order.OffsetYs != nil && len(merged) != len(order.ItemIDs) {
			// Client OffsetYs align to visible-only payload; drop when hidden slots were inserted.
			cp.OffsetYs = nil
		}
		expanded = append(expanded, cp)
	}
	return expanded, submittedIDs, byID, nil
}

// requireEditOnLoadedItems checks CanEdit against ACL already attached on byID items.
// IDs missing from byID are skipped (ReorderItems returns 409 on set mismatch). No GetItem / ACL reload.
func (h handler) requireEditOnLoadedItems(w http.ResponseWriter, userPtr *User, byID map[int64]Item, ids []int64) bool {
	seen := map[int64]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		item, ok := byID[id]
		if !ok {
			continue
		}
		if !replyIfCannotEdit(w, aclStateFromItem(item), userPtr) {
			return false
		}
	}
	return true
}

// expandBacklogWithHidden merges the cards the user cannot see into the submitted (visible) order. It reads the
// light BacklogOrder (id + ACL columns) and loads allowlist entries only for cards whose view or edit access is
// restricted. byID carries the ACL state of every backlog card for requireEditOnLoadedItems; ids missing from it
// are skipped there, and ReorderBacklog answers 409 for them.
func (h handler) expandBacklogWithHidden(ctx context.Context, visible []int64, user *User) ([]int64, map[int64]Item, error) {
	cards, err := h.repo.BacklogOrder(ctx)
	if err != nil {
		return nil, nil, err
	}
	var entries map[int64]ItemACL
	if ids := aclRestrictedIDs(cards); len(ids) > 0 {
		if entries, err = h.repo.ListACLEntriesForItems(ctx, ids); err != nil {
			return nil, nil, err
		}
	}
	attachACLState(cards, entries)
	old := make([]int64, 0, len(cards))
	byID := make(map[int64]Item, len(cards))
	hidden := map[int64]struct{}{}
	for _, it := range cards {
		old = append(old, it.ID)
		byID[it.ID] = it
		if !CanView(aclStateFromItem(it), user) {
			hidden[it.ID] = struct{}{}
		}
	}
	return mergeHiddenIntoOrder(old, visible, hidden), byID, nil
}

// aclRestrictedIDs lists the cards whose view or edit decision needs an allowlist entry.
func aclRestrictedIDs(items []Item) []int64 {
	var ids []int64
	for _, it := range items {
		if it.ViewAccess == ViewAccessRestricted || it.EditAccess == EditAccessRestricted {
			ids = append(ids, it.ID)
		}
	}
	return ids
}

func (h handler) requireEditOnItemIDs(w http.ResponseWriter, r *http.Request, ids []int64) bool {
	seen := map[int64]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		item, err := h.repo.GetItem(r.Context(), id)
		if err != nil {
			// Unknown / missing ids: let Reorder* return ErrItemOrderMismatch (409).
			if err == ErrNotFound {
				continue
			}
			fail(w, err)
			return false
		}
		if _, ok := h.requireEdit(w, r, item); !ok {
			return false
		}
	}
	return true
}
