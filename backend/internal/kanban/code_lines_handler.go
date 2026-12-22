package kanban

import (
	"errors"
	"net/http"
	"strconv"
)

// codeLineCreateMaxBodyBytes fits the largest valid create body (a fully \u-escaped note).
const codeLineCreateMaxBodyBytes = 16 << 10

// codeLineHandler serves the line count records. The project check is shared with other features,
// so it is passed in.
type codeLineHandler struct {
	repo             CodeLineRepository
	requireProjectID func(http.ResponseWriter, *http.Request) (int64, bool)
}

func (h codeLineHandler) listCodeLineRecords(w http.ResponseWriter, r *http.Request) {
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	list, err := h.repo.ListCodeLineRecords(r.Context(), projectID)
	if err != nil {
		fail(w, err)
		return
	}
	if list == nil {
		list = []CodeLineRecord{}
	}
	reply(w, 200, map[string][]CodeLineRecord{"items": list})
}

func (h codeLineHandler) createCodeLineRecord(w http.ResponseWriter, r *http.Request) {
	actor, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	var body CodeLineRecordInput
	if !decodeWithLimit(w, r, &body, codeLineCreateMaxBodyBytes) {
		return
	}
	prepared, problem := prepareCodeLineRecordInput(body)
	if problem != "" {
		invalid(w, problem)
		return
	}
	created, err := h.repo.CreateCodeLineRecord(r.Context(), projectID, actor.ID, prepared)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, created)
}

func (h codeLineHandler) deleteCodeLineRecord(w http.ResponseWriter, r *http.Request) {
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		invalid(w, "コード行数の記録IDが不正です。")
		return
	}
	projectID, ok := h.requireProjectID(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteCodeLineRecord(r.Context(), projectID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			reply(w, 404, map[string]string{"message": "コード行数の記録が見つかりません。"})
			return
		}
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

// registerCodeLineRoutes registers the line count record routes.
func registerCodeLineRoutes(mux routeRegistrar, h handler) {
	lines := codeLineHandler{repo: h.repo, requireProjectID: h.requireQueryProjectID}
	mux.HandleFunc("GET /api/code-line-records", lines.listCodeLineRecords)
	mux.HandleFunc("POST /api/code-line-records", lines.createCodeLineRecord)
	mux.HandleFunc("DELETE /api/code-line-records/{id}", lines.deleteCodeLineRecord)
}
