package kanban

import (
	"errors"
	"net/http"
	"slices"
)

// relatedItemsToSave checks the peers a request adds to or removes from before, and returns the
// list to store: sent, plus the peers of before the caller cannot see. Those were never shown to
// the caller, so leaving them out of sent is not a request to remove them.
//
// A peer in a project the caller may not use is answered like one that does not exist.
func (h handler) relatedItemsToSave(w http.ResponseWriter, r *http.Request, before, sent []RelatedItem) ([]RelatedItem, bool) {
	pid := scopedProjectID(r.Context())
	if !relatedWithinScope(pid, before) || !relatedWithinScope(pid, sent) {
		reply(w, 403, map[string]string{"message": msgEditForbidden})
		return nil, false
	}
	user, ok := requireUser(w, r)
	if !ok {
		return nil, false
	}
	peers, err := h.loadRelatedPeersForView(r.Context(), collectRelatedPeerKeys([]Item{{RelatedItems: before}}))
	if err != nil {
		fail(w, err)
		return nil, false
	}
	shown := visibleRelatedItems(before, peers, &user)
	known := relatedItemPeerSet(before)
	for _, rel := range relatedItemPeersDiff(shown, sent) {
		peer, err := h.repo.GetItemByNumber(r.Context(), rel.Number, rel.ProjectID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			fail(w, err)
			return nil, false
		}
		if err != nil || !user.canAccessProject(rel.ProjectID) {
			key, _ := relatedItemPeerKey(rel)
			if _, stored := known[key]; stored && user.canAccessProject(rel.ProjectID) {
				continue // trashed after the caller read the item
			}
			fail(w, ErrRelatedItem)
			return nil, false
		}
		st, err := h.loadItemACLState(r.Context(), peer)
		if err != nil {
			fail(w, err)
			return nil, false
		}
		if !CanEdit(st, &user) {
			reply(w, 403, map[string]string{"message": msgEditForbidden})
			return nil, false
		}
	}
	return withHiddenRelatedItems(before, shown, sent), true
}

// withHiddenRelatedItems puts the items of before that are not in shown back into sent, as near to
// their old position as the length of sent allows.
func withHiddenRelatedItems(before, shown, sent []RelatedItem) []RelatedItem {
	visible, out := relatedItemPeerSet(shown), slices.Clone(sent)
	taken := relatedItemPeerSet(sent)
	for i, rel := range before {
		key, isItem := relatedItemPeerKey(rel)
		if !isItem {
			continue
		}
		if _, ok := visible[key]; ok {
			continue
		}
		if _, ok := taken[key]; ok {
			continue
		}
		out = slices.Insert(out, min(i, len(out)), rel)
	}
	return out
}
