package kanban

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxLoginNameLength = 80 // users.login_name

	msgInvitationID       = "招待IDが不正です。"
	msgInvitationName     = "招待する人のログイン名を、80文字以内で入力してください。"
	msgInvitationNotFound = "招待が見つかりません。期限が切れたか、取り消されました。"
	msgAlreadyMember      = "既に参加者です。"
)

var msgInvitationLimit = fmt.Sprintf("招待中は %d 件までです。使わない招待を取り消してください。", maxProjectInvitations)

// invitationLoginName reads the name to invite. It only refuses what cannot be a login name at all, and
// says nothing about whether anyone has it.
func invitationLoginName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	return name, name != "" && utf8.RuneCountInString(name) <= maxLoginNameLength && !strings.ContainsFunc(name, unicode.IsControl)
}

func (h handler) listProjectInvitations(w http.ResponseWriter, r *http.Request) {
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	if _, _, ok := h.requireProjectManager(w, r, id, msgMemberManageForbidden); !ok {
		return
	}
	list, err := h.repo.ListProjectInvitations(r.Context(), id, h.now())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string][]ProjectInvitation{"invitations": list})
}

// inviteToProject must answer the same whether or not anyone has the login name.
func (h handler) inviteToProject(w http.ResponseWriter, r *http.Request) {
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	_, actor, ok := h.requireProjectManager(w, r, id, msgMemberManageForbidden)
	if !ok {
		return
	}
	var in struct {
		LoginName string `json:"loginName"`
	}
	if !decode(w, r, &in) {
		return
	}
	loginName, ok := invitationLoginName(in.LoginName)
	if !ok {
		invalid(w, msgInvitationName)
		return
	}
	if !h.memberAdds.Try(actor.ID, h.now()) {
		reply(w, http.StatusTooManyRequests, map[string]string{"message": msgMemberAddLimit})
		return
	}
	inv, created, err := h.repo.InviteToProject(r.Context(), id, actor.ID, loginName, h.now())
	switch {
	case errors.Is(err, ErrAlreadyMember):
		replyCode(w, http.StatusConflict, "already_member", msgAlreadyMember)
	case errors.Is(err, ErrInvitationLimit):
		replyCode(w, http.StatusConflict, "invitation_limit", msgInvitationLimit)
	case err != nil:
		failProject(w, err)
	case created:
		auditProjectInvitation("project.member.invite", actor.ID, id, inv.ID, clientIP(r), "target_user_id", inv.userID)
		reply(w, 201, inv)
	default:
		reply(w, 200, inv)
	}
}

func (h handler) cancelProjectInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := projectPathID(w, r)
	if !ok {
		return
	}
	invitationID, ok := pathID(w, r, "invitationId", msgInvitationID)
	if !ok {
		return
	}
	_, actor, ok := h.requireProjectManager(w, r, id, msgMemberManageForbidden)
	if !ok {
		return
	}
	if err := h.repo.CancelProjectInvitation(r.Context(), id, invitationID); err != nil {
		failNotFound(w, err, msgInvitationNotFound)
		return
	}
	auditProjectInvitation("project.member.invite_cancel", actor.ID, id, invitationID, clientIP(r))
	w.WriteHeader(204)
}

func (h handler) listReceivedInvitations(w http.ResponseWriter, r *http.Request) {
	user, ok := requireUser(w, r)
	if !ok {
		return
	}
	list, err := h.repo.ListReceivedInvitations(r.Context(), user.ID, h.now())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, map[string][]ReceivedInvitation{"invitations": list})
}

func (h handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	user, id, ok := invitedCaller(w, r)
	if !ok {
		return
	}
	projectID, err := h.repo.AcceptInvitation(r.Context(), id, user.ID, h.now())
	if err != nil {
		failNotFound(w, err, msgInvitationNotFound)
		return
	}
	auditProjectInvitation("project.member.invite_accept", user.ID, projectID, id, clientIP(r))
	reply(w, 200, map[string]int64{"projectId": projectID})
}

func (h handler) declineInvitation(w http.ResponseWriter, r *http.Request) {
	user, id, ok := invitedCaller(w, r)
	if !ok {
		return
	}
	projectID, err := h.repo.DeclineInvitation(r.Context(), id, user.ID, h.now())
	if err != nil {
		failNotFound(w, err, msgInvitationNotFound)
		return
	}
	auditProjectInvitation("project.member.invite_decline", user.ID, projectID, id, clientIP(r))
	w.WriteHeader(204)
}

// invitedCaller reads who answers which invitation.
func invitedCaller(w http.ResponseWriter, r *http.Request) (User, int64, bool) {
	id, ok := pathID(w, r, "id", msgInvitationID)
	if !ok {
		return User{}, 0, false
	}
	user, ok := requireUser(w, r)
	return user, id, ok
}

func registerProjectInvitationRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/projects/{id}/invitations", h.listProjectInvitations)
	mux.HandleFunc("POST /api/projects/{id}/invitations", h.inviteToProject)
	mux.HandleFunc("DELETE /api/projects/{id}/invitations/{invitationId}", h.cancelProjectInvitation)
	mux.HandleFunc("GET /api/invitations", h.listReceivedInvitations)
	mux.HandleFunc("POST /api/invitations/{id}/accept", h.acceptInvitation)
	mux.HandleFunc("POST /api/invitations/{id}/decline", h.declineInvitation)
}
