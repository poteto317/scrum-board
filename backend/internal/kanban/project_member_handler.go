package kanban

import (
	"errors"
	"net/http"
	"strings"
)

const (
	memberAddsPerHour = 30

	msgMemberManageForbidden = "参加者を変更できるのは、プロジェクトの作成者と管理者だけです。"
	msgMemberAddIsInvite     = "参加者の追加は、招待に変わりました。画面を再読み込みしてください。"
	msgMemberNotFound        = "参加者が見つかりません。"
	msgMemberIsCreator       = "プロジェクトの作成者は、参加者から外せません。"
	msgMemberAddLimit        = "参加者の追加と招待が多すぎます。時間をおいて再試行してください。"
	msgMemberLoginRequired   = "追加する人のログイン名を入力してください。"
)

// projectMember is a member as the other members see them.
type projectMember struct {
	ID          int64  `json:"id"`
	LoginName   string `json:"loginName"`
	DisplayName string `json:"displayName"`
	IsCreator   bool   `json:"isCreator"`
}

func newProjectMember(p Project, u User) projectMember {
	return projectMember{
		ID: u.ID, LoginName: u.LoginName, DisplayName: u.DisplayName,
		IsCreator: p.createdBy(u.ID),
	}
}

// requireProjectAccess loads the project for its member or an admin. Anyone else gets the 404 of an
// unknown project.
func (h handler) requireProjectAccess(w http.ResponseWriter, r *http.Request, id int64) (Project, User, bool) {
	user, ok := requireUser(w, r)
	if !ok {
		return Project{}, User{}, false
	}
	p, err := h.repo.GetProject(r.Context(), id)
	if err != nil {
		failProject(w, err)
		return Project{}, User{}, false
	}
	return p, user, true
}

// requireProjectManager is requireProjectAccess for the creator and admins; other members get 403.
func (h handler) requireProjectManager(w http.ResponseWriter, r *http.Request, id int64, forbidden string) (Project, User, bool) {
	p, user, ok := h.requireProjectAccess(w, r, id)
	if !ok {
		return Project{}, User{}, false
	}
	if !user.canManageProject(p) {
		reply(w, 403, map[string]string{"message": forbidden})
		return Project{}, User{}, false
	}
	return p, user, true
}

func (h handler) listProjectMembers(w http.ResponseWriter, r *http.Request) {
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	p, _, ok := h.requireProjectAccess(w, r, id)
	if !ok {
		return
	}
	users, err := h.repo.ListProjectMembers(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	members := make([]projectMember, 0, len(users))
	for _, u := range users {
		members = append(members, newProjectMember(p, u))
	}
	reply(w, 200, map[string][]projectMember{"members": members})
}

// addProjectMember adds a member at once, which only admins may do: it tells whether a login name exists,
// and asks nobody. The creator invites (inviteToProject).
func (h handler) addProjectMember(w http.ResponseWriter, r *http.Request) {
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	p, actor, ok := h.requireProjectManager(w, r, id, msgMemberManageForbidden)
	if !ok {
		return
	}
	if actor.Role != RoleAdmin { // also tells those who still have the old page open
		reply(w, 403, map[string]string{"message": msgMemberAddIsInvite})
		return
	}
	var in struct {
		LoginName string `json:"loginName"`
	}
	if !decode(w, r, &in) {
		return
	}
	loginName := strings.TrimSpace(in.LoginName)
	if loginName == "" {
		invalid(w, msgMemberLoginRequired)
		return
	}
	if !h.memberAdds.Try(actor.ID, h.now()) {
		reply(w, http.StatusTooManyRequests, map[string]string{"message": msgMemberAddLimit})
		return
	}
	user, err := h.repo.GetUserByLoginName(r.Context(), loginName)
	if err != nil {
		failNotFound(w, err, "ユーザーが見つかりません。")
		return
	}
	added, err := h.repo.AddProjectMember(r.Context(), id, user.ID)
	if errors.Is(err, ErrNotFound) { // a trial, or the user or the project is gone
		failNotFound(w, err, "ユーザーが見つかりません。")
		return
	}
	if err != nil {
		failProject(w, err)
		return
	}
	status := 200
	if added {
		status = 201
		auditProjectMember("project.member.add", actor.ID, id, user.ID, clientIP(r))
	}
	reply(w, status, newProjectMember(p, user))
}

// removeProjectMember lets the creator and admins remove a member, and members leave by themselves.
func (h handler) removeProjectMember(w http.ResponseWriter, r *http.Request) {
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	userID, ok := pathID(w, r, "userId", "ユーザーIDが不正です。")
	if !ok {
		return
	}
	p, actor, ok := h.requireProjectAccess(w, r, id)
	if !ok {
		return
	}
	if userID != actor.ID && !actor.canManageProject(p) {
		reply(w, 403, map[string]string{"message": msgMemberManageForbidden})
		return
	}
	if p.createdBy(userID) {
		invalid(w, msgMemberIsCreator)
		return
	}
	if err := h.repo.RemoveProjectMember(r.Context(), id, userID); err != nil {
		if errors.Is(err, ErrNotFound) {
			reply(w, 404, map[string]string{"message": msgMemberNotFound})
			return
		}
		fail(w, err)
		return
	}
	auditProjectMember("project.member.remove", actor.ID, id, userID, clientIP(r))
	w.WriteHeader(204)
}

// registerProjectMemberRoutes registers the project member routes.
func registerProjectMemberRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/projects/{id}/members", h.listProjectMembers)
	mux.HandleFunc("POST /api/projects/{id}/members", h.addProjectMember)
	mux.HandleFunc("DELETE /api/projects/{id}/members/{userId}", h.removeProjectMember)
}
