package kanban

import "encoding/json"

// boardResponseBody is the GET /api/board payload. Items drop empty preview-only
// fields without changing the shared Item JSON tags used by detail/backlog/archive.
type boardResponseBody struct {
	Columns  []Column         `json:"columns"`
	Items    []map[string]any `json:"items"`
	Settings BoardSettings    `json:"settings"`
}

func boardResponse(b Board) (boardResponseBody, error) {
	items := make([]map[string]any, 0, len(b.Items))
	for _, it := range b.Items {
		m, err := boardItemMap(it)
		if err != nil {
			return boardResponseBody{}, err
		}
		items = append(items, m)
	}
	return boardResponseBody{Columns: b.Columns, Items: items, Settings: b.Settings}, nil
}

func boardItemMap(it Item) (map[string]any, error) {
	raw, err := json.Marshal(it)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	// Board never exposes solution (list SQL clears it; force-delete if a path forgets).
	delete(m, "solution")
	if s, ok := m["closeReason"].(string); ok && s == "" {
		delete(m, "closeReason")
	}
	for _, k := range []string{"prTitles", "prUrls", "relatedItems"} {
		v, ok := m[k]
		if !ok || v == nil {
			delete(m, k)
			continue
		}
		if a, ok := v.([]any); ok && len(a) == 0 {
			delete(m, k)
		}
	}
	return m, nil
}
