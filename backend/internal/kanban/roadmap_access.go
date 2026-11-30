package kanban

import (
	"errors"
	"net/http"
)

func (h handler) loadRoadmapProject(w http.ResponseWriter, r *http.Request, projectID int64) (Project, bool) {
	p, err := h.repo.GetProject(r.Context(), projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			failProject(w, ErrNotFound)
			return Project{}, false
		}
		fail(w, err)
		return Project{}, false
	}
	return p, true
}

func (h handler) requireRoadmapView(w http.ResponseWriter, r *http.Request, projectID int64) bool {
	p, ok := h.loadRoadmapProject(w, r, projectID)
	if !ok {
		return false
	}
	return h.allowRoadmapView(w, r, p)
}

func (h handler) allowRoadmapView(w http.ResponseWriter, r *http.Request, p Project) bool {
	if p.RoadmapView == RoadmapViewPublic {
		return true
	}
	if _, ok := CurrentUser(r.Context()); !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return false
	}
	return true
}

func (h handler) requireRoadmapEdit(w http.ResponseWriter, r *http.Request, projectID int64) bool {
	p, ok := h.loadRoadmapProject(w, r, projectID)
	if !ok {
		return false
	}
	if !h.allowRoadmapView(w, r, p) {
		return false
	}
	user, ok := CurrentUser(r.Context())
	if !ok {
		reply(w, 401, map[string]string{"message": msgLoginRequired})
		return false
	}
	if p.RoadmapEdit == RoadmapEditAdmins && user.Role != RoleAdmin {
		reply(w, 403, map[string]string{"message": msgEditForbidden})
		return false
	}
	return true
}
