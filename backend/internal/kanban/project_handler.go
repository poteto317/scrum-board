package kanban

import (
	"net/http"
	"strings"
)

func projectPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return pathID(w, r, "id", "プロジェクトIDが不正です。")
}

func failProject(w http.ResponseWriter, err error) {
	failNotFound(w, err, "プロジェクトが見つかりません。")
}

func (h handler) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.repo.ListProjects(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	if projects == nil {
		projects = []Project{}
	}
	hidden, err := h.hiddenAmong(r, projects)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string]any{"projects": projectsFor(r, projects), "hiddenProjectIds": hidden})
}

// projectsFor fills CanManage for the caller of r.
func projectsFor(r *http.Request, projects []Project) []Project {
	user, ok := CurrentUser(r.Context())
	for i := range projects {
		projects[i].CanManage = ok && user.canManageProject(projects[i])
		if projects[i].Platforms == nil {
			projects[i].Platforms = []string{}
		}
	}
	return projects
}

func projectFor(r *http.Request, p Project) Project { return projectsFor(r, []Project{p})[0] }

func (h handler) createProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	// Name rules live in CreateProject / normalizeProjectName (repo). No duplicate check here.
	p, err := h.repo.CreateProject(r.Context(), in.Name)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, projectFor(r, p))
}

func (h handler) updateProject(w http.ResponseWriter, r *http.Request) {
	n, ok := projectPathID(w, r)
	if !ok {
		return
	}
	var in ProjectPatch
	if !decode(w, r, &in) {
		return
	}
	if in.Empty() {
		invalid(w, "更新する項目を指定してください。")
		return
	}
	if in.RoadmapView != nil || in.RoadmapEdit != nil {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
	}
	if in.Platforms != nil {
		if _, _, ok := h.requireProjectManager(w, r, n, "対象環境を変更できるのは、作成者と管理者だけです。"); !ok {
			return
		}
	}
	if in.DrawMyMapEmbedURL != nil {
		if !h.requireRoadmapEdit(w, r, n) {
			return
		}
		trimmed := strings.TrimSpace(*in.DrawMyMapEmbedURL)
		in.DrawMyMapEmbedURL = &trimmed
		if trimmed != "" && !validateDrawMyMapEmbedURL(trimmed) {
			invalid(w, "draw-my-map の共有閲覧 URL（https・パスに /share/ を含む）を指定してください。")
			return
		}
	}
	if in.RepositoryURL != nil {
		trimmed := strings.TrimSpace(*in.RepositoryURL)
		in.RepositoryURL = &trimmed
		if !validateRepositoryURL(trimmed) {
			invalid(w, "リポジトリ URL は https で、ホストがあり、ユーザー情報を含まないものにしてください（最大 2048 文字）。")
			return
		}
	}
	p, err := h.repo.PatchProject(r.Context(), n, in)
	if err != nil {
		failProject(w, err)
		return
	}
	reply(w, 200, projectFor(r, p))
}

func (h handler) deleteProject(w http.ResponseWriter, r *http.Request) {
	n, ok := projectPathID(w, r)
	if !ok {
		return
	}
	if _, _, ok := h.requireProjectManager(w, r, n, "プロジェクトを削除できるのは、作成者と管理者だけです。"); !ok {
		return
	}
	if err := h.repo.DeleteProject(r.Context(), n); err != nil {
		failProject(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h handler) reorderProjects(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectIDs []int64 `json:"projectIds"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := validateProjectOrder(in.ProjectIDs); err != nil {
		fail(w, err)
		return
	}
	projects, err := h.repo.ReorderProjects(r.Context(), in.ProjectIDs)
	if err != nil {
		fail(w, err)
		return
	}
	if projects == nil {
		projects = []Project{}
	}
	reply(w, 200, map[string][]Project{"projects": projectsFor(r, projects)})
}

// registerProjectRoutes registers the project routes.
func registerProjectRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/projects", h.listProjects)
	mux.HandleFunc("POST /api/projects", h.createProject)
	mux.HandleFunc("PATCH /api/projects/{id}", h.updateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", h.deleteProject)
	mux.HandleFunc("PUT /api/projects/order", h.reorderProjects)
	mux.HandleFunc("PUT /api/projects/{id}/hidden", h.putProjectHidden)
	mux.HandleFunc("GET /api/projects/{id}/tech-doc", h.getProjectTechDoc)
	mux.HandleFunc("PUT /api/projects/{id}/tech-doc", h.putProjectTechDoc)
}
