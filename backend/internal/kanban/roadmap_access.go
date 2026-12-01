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

// requireRoadmapProject parses ?projectId= and loads the project in one GetProject
// (existence + auth payload). Invalid/missing query → 400; missing row → 404.
func (h handler) requireRoadmapProject(w http.ResponseWriter, r *http.Request) (Project, bool) {
	pid, ok, err := optionalQueryProjectID(r)
	if err != nil {
		invalid(w, "projectId は正の整数で指定してください。")
		return Project{}, false
	}
	if !ok {
		invalid(w, "projectId を指定してください。")
		return Project{}, false
	}
	return h.loadRoadmapProject(w, r, pid)
}

// requireRoadmapProjectView loads ?projectId= and enforces roadmap view ACL.
func (h handler) requireRoadmapProjectView(w http.ResponseWriter, r *http.Request) (Project, bool) {
	p, ok := h.requireRoadmapProject(w, r)
	if !ok {
		return Project{}, false
	}
	if !h.allowRoadmapView(w, r, p) {
		return Project{}, false
	}
	return p, true
}
