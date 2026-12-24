package kanban

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const maxItemTitleBatch = 100

type itemTitle struct {
	Number int64  `json:"number"`
	Title  string `json:"title"`
}

// itemTitles resolves the item numbers written in a text body. An item the caller cannot view is left out, the same
// way as a missing one.
func (h handler) itemTitles(w http.ResponseWriter, r *http.Request) {
	projectID, present, err := optionalQueryProjectID(r)
	if err != nil || !present {
		invalid(w, "projectId は正の整数を1つ指定してください。")
		return
	}
	keys, ok := itemTitleKeys(projectID, r.URL.Query().Get("numbers"))
	if !ok {
		invalid(w, "numbers は正の整数をカンマ区切りで100件まで指定してください。")
		return
	}
	peers, err := h.loadRelatedPeersForView(r.Context(), keys)
	if err != nil {
		fail(w, err)
		return
	}
	user := requestUserPtr(r)
	items := []itemTitle{}
	for key, peer := range peers {
		if CanView(aclStateFromItem(peer), user) {
			items = append(items, itemTitle{Number: key.Number, Title: peer.Title})
		}
	}
	slices.SortFunc(items, func(a, b itemTitle) int { return cmp.Compare(a.Number, b.Number) })
	reply(w, http.StatusOK, map[string][]itemTitle{"items": items})
}

// itemTitleKeys parses the comma separated numbers, dropping duplicates. The limit counts the values as sent.
func itemTitleKeys(projectID int64, raw string) ([]RelatedPeerKey, bool) {
	parts := strings.Split(raw, ",")
	if len(parts) > maxItemTitleBatch {
		return nil, false
	}
	keys := make([]RelatedPeerKey, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.ParseInt(part, 10, 64)
		if err != nil || number <= 0 {
			return nil, false
		}
		key := RelatedPeerKey{ProjectID: projectID, Number: number}
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys, true
}
