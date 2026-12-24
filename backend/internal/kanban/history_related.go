package kanban

import (
	"context"
	"encoding/json"
)

// historyForViewer drops the related items the viewer cannot see from the recorded changes. A
// change that then says nothing is dropped, and so is an event left without changes and note.
// Related items in the trash stay: they were there when the change was made.
func (h handler) historyForViewer(ctx context.Context, events []HistoryEvent, viewer *User) ([]HistoryEvent, error) {
	// Each relatedItems change takes two entries: before, then after.
	var lists []Item
	for _, e := range events {
		for _, c := range e.Changes {
			if c.Field == "relatedItems" {
				lists = append(lists, Item{RelatedItems: parseRelatedHistory(c.Before)}, Item{RelatedItems: parseRelatedHistory(c.After)})
			}
		}
	}
	if len(lists) == 0 {
		return events, nil
	}
	if err := filterRelatedItemsByPeers(ctx, lists, viewer, h.loadRelatedPeersWithTrash); err != nil {
		return nil, err
	}
	out := make([]HistoryEvent, 0, len(events))
	next := 0
	for _, e := range events {
		changes := make([]HistoryChange, 0, len(e.Changes))
		for _, c := range e.Changes {
			if c.Field == "relatedItems" {
				if c.Before != "" {
					c.Before = relatedItemsJSON(lists[next].RelatedItems)
				}
				c.After = relatedItemsJSON(lists[next+1].RelatedItems)
				next += 2
				if c.Before == c.After {
					continue
				}
			}
			changes = append(changes, c)
		}
		if len(changes) == 0 && len(e.Changes) > 0 && e.Note == "" && e.EvidenceURL == "" {
			continue
		}
		e.Changes = changes
		out = append(out, e)
	}
	return out, nil
}

// parseRelatedHistory reads what relatedItemsJSON wrote. Imported history may hold any JSON: what
// cannot be read is treated as empty, because it cannot be checked against the viewer.
func parseRelatedHistory(s string) []RelatedItem {
	var items []RelatedItem
	if json.Unmarshal([]byte(s), &items) != nil {
		return nil
	}
	return items
}
