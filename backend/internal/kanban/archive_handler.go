package kanban

import (
	"errors"
	"net/http"
	"strconv"
)

var (
	errArchiveListQuery  = errors.New("archive list query invalid")
	errArchiveListBefore = errors.New("archive list before invalid")
)

func (h handler) archiveRepository(w http.ResponseWriter) (ArchiveRepository, bool) {
	repo, ok := h.repo.(ArchiveRepository)
	if !ok {
		reply(w, http.StatusServiceUnavailable, map[string]string{"message": "アーカイブ機能を利用できません。"})
		return nil, false
	}
	return repo, true
}

func (h handler) archiveProjectID(r *http.Request) (int64, error) {
	projectID, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		return 0, err
	}
	if scoped {
		return projectID, nil
	}
	return h.activeProjectForByNumber(r.Context())
}

func parseArchiveListLimit(r *http.Request) (int, error) {
	values, exists := r.URL.Query()["limit"]
	if !exists {
		return defaultArchiveListLimit, nil
	}
	if len(values) != 1 {
		return 0, errArchiveListQuery
	}
	n, err := strconv.Atoi(values[0])
	if err != nil || n < 1 || n > maxArchiveListLimit {
		return 0, errArchiveListQuery
	}
	return n, nil
}

func parseArchiveListBefore(r *http.Request) (int64, error) {
	values, exists := r.URL.Query()["before"]
	if !exists {
		return 0, nil
	}
	if len(values) != 1 {
		return 0, errArchiveListQuery
	}
	n, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || n <= 0 {
		return 0, errArchiveListQuery
	}
	return n, nil
}

func (h handler) listArchivedItems(w http.ResponseWriter, r *http.Request) {
	repo, ok := h.archiveRepository(w)
	if !ok {
		return
	}
	projectID, err := h.archiveProjectID(r)
	if err != nil {
		fail(w, err)
		return
	}
	limit, err := parseArchiveListLimit(r)
	if err != nil {
		invalid(w, "limit が不正です。")
		return
	}
	before, err := parseArchiveListBefore(r)
	if err != nil {
		invalid(w, "before が不正です。")
		return
	}
	if projectID == 0 { // the viewer may use no project
		reply(w, http.StatusOK, map[string]any{"items": []Item{}, "nextBefore": 0})
		return
	}
	items, nextBefore, err := repo.ListArchivedItems(r.Context(), projectID, limit, before)
	if err != nil {
		if errors.Is(err, errArchiveListBefore) {
			invalid(w, "before が不正です。")
			return
		}
		fail(w, err)
		return
	}
	visible, err := h.filterBoardItems(r.Context(), items, requestUserPtr(r))
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"items": visible, "nextBefore": nextBefore})
}

func (h handler) restoreArchivedItem(w http.ResponseWriter, r *http.Request) {
	id, ok := id(w, r)
	if !ok {
		return
	}
	repo, ok := h.archiveRepository(w)
	if !ok {
		return
	}
	projectID, err := h.archiveProjectID(r)
	if err != nil {
		fail(w, err)
		return
	}
	item, err := h.repo.GetItem(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if item.ProjectID != projectID || item.ArchivedAt == nil {
		fail(w, ErrNotFound)
		return
	}
	user, ok := h.requireEdit(w, r, item)
	if !ok {
		return
	}
	restored, err := repo.RestoreArchivedItem(r.Context(), id, projectID)
	if err != nil {
		fail(w, err)
		return
	}
	if err = h.enrichItemForReply(r.Context(), &restored, user); err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, restored)
}

func (h handler) autoArchive(w http.ResponseWriter, r *http.Request) {
	ctx, authorized := h.requireJobRunnerAuth(w, r)
	if !authorized {
		return
	}
	repo, ok := h.archiveRepository(w)
	if !ok {
		return
	}
	count, err := repo.ArchiveDoneItems(ctx)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]int{"archived": count})
}

// registerArchiveRoutes registers the archive and doubled-text repair routes.
func registerArchiveRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/archive", h.listArchivedItems)
	mux.HandleFunc("POST /api/archive/auto-archive", h.autoArchive)
	mux.HandleFunc("POST /api/admin/repair-doubled-text", h.repairDoubledText)
	mux.HandleFunc("POST /api/items/{id}/unarchive", h.restoreArchivedItem)
}
