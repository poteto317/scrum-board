package kanban

import (
	"net/http"
	"strings"
	"unicode/utf8"
)

func (h handler) searchItems(w http.ResponseWriter, r *http.Request) {
	user, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	var in struct {
		ProjectID int64   `json:"projectId"`
		Query     *string `json:"query"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ProjectID <= 0 || in.Query == nil || utf8.RuneCountInString(*in.Query) > 200 {
		reply(w, 400, map[string]string{"message": "正のプロジェクトIDと200文字以内の検索語を指定してください。"})
		return
	}
	terms := strings.Fields(*in.Query)
	if len(terms) > 20 {
		reply(w, 400, map[string]string{"message": "検索語は20語以内で指定してください。"})
		return
	}
	const limit = 20
	type result struct {
		ProjectID int64  `json:"projectId"`
		Number    int64  `json:"number"`
		Title     string `json:"title"`
		Archived  bool   `json:"archived"`
	}
	out := struct {
		Items   []result `json:"items"`
		HasMore bool     `json:"hasMore"`
	}{Items: []result{}}
	if len(terms) == 0 {
		reply(w, 200, out)
		return
	}
	rows, err := h.repo.SearchProjectItems(r.Context(), in.ProjectID, ItemSearch{
		Terms: terms, Viewer: itemSearchViewer(&user), OmitNumberMatch: true, FetchLimit: limit + 1,
	})
	if err != nil {
		fail(w, err)
		return
	}
	if len(rows) > limit {
		out.HasMore = true
		rows = rows[:limit]
	}
	for _, it := range rows {
		out.Items = append(out.Items, result{ProjectID: it.ProjectID, Number: it.Number, Title: it.Title, Archived: it.ArchivedAt != nil})
	}
	reply(w, 200, out)
}
