package kanban

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

func (h handler) listUsers(w http.ResponseWriter, r *http.Request) {
	viewer, ok := requireUser(w, r)
	if !ok {
		return
	}
	users, err := h.visibleUsers(r.Context(), viewer)
	if err != nil {
		fail(w, err)
		return
	}
	out, err := h.userPublics(r.Context(), users)
	if err != nil {
		fail(w, err)
		return
	}
	if viewer.Role != RoleAdmin {
		for i := range out {
			if out[i].ID != viewer.ID {
				out[i].Role = ""
			}
		}
	}
	reply(w, 200, out)
}

// visibleUsers are the users viewer may know of, by id: everyone for an admin, otherwise viewer and
// those who share a project with viewer.
func (h handler) visibleUsers(ctx context.Context, viewer User) ([]User, error) {
	if viewer.Role == RoleAdmin {
		return h.repo.ListUsers(ctx)
	}
	users, err := h.repo.ListCoMembers(ctx, viewer.ID)
	if err != nil {
		return nil, err
	}
	users = append(users, viewer)
	slices.SortFunc(users, func(a, b User) int { return cmp.Compare(a.ID, b.ID) })
	return users, nil
}

func (h handler) createUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	var in struct {
		LoginName   string  `json:"loginName"`
		Password    string  `json:"password"`
		DisplayName string  `json:"displayName"`
		Role        *string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	role := ""
	if in.Role != nil {
		role = *in.Role
	}
	created, err := h.repo.CreateUser(r.Context(), UserCreateInput{
		LoginName:   in.LoginName,
		Password:    in.Password,
		DisplayName: in.DisplayName,
		Role:        role,
	})
	if err != nil {
		failUserWrite(w, err)
		return
	}
	auditUserCreate(actor.ID, clientIP(r), created)
	pub, err := h.userPublic(r.Context(), created)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, pub)
}

func (h handler) patchUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireAdmin(w, r)
	if !ok {
		return
	}
	id, ok := id(w, r)
	if !ok {
		return
	}
	var in struct {
		DisplayName     *string         `json:"displayName"`
		Role            *string         `json:"role"`
		Disabled        *bool           `json:"disabled"`
		Password        *string         `json:"password"`
		CurrentPassword *string         `json:"currentPassword"`
		FirebaseUID     json.RawMessage `json:"firebaseUid"`
	}
	if !decode(w, r, &in) {
		return
	}
	firebasePresent, firebaseUID, firebaseOK := parseOptionalFirebaseUID(in.FirebaseUID)
	if !firebaseOK {
		invalid(w, msgUserInvalid)
		return
	}
	if in.DisplayName == nil && in.Role == nil && in.Disabled == nil && in.Password == nil && !firebasePresent {
		invalid(w, msgUserInvalid)
		return
	}
	if in.DisplayName != nil {
		trimmed := strings.TrimSpace(*in.DisplayName)
		in.DisplayName = &trimmed
	}
	// Self password change: require currentPassword and re-issue Cookie (do not use UpdateUser alone).
	// Password-only on this path — mixing other fields would be a second non-atomic UpdateUser.
	// Audit for password is emitted inside changeOwnPasswordAndReissue only (no double user.update).
	if in.Password != nil && id == actor.ID {
		if in.DisplayName != nil || in.Role != nil || in.Disabled != nil || firebasePresent {
			invalid(w, msgUserInvalid)
			return
		}
		if in.CurrentPassword == nil || *in.CurrentPassword == "" {
			reply(w, 401, map[string]string{"message": msgCurrentPassword})
			return
		}
		user, ok := h.changeOwnPasswordAndReissue(w, r, actor, *in.CurrentPassword, *in.Password, h.now().UTC())
		if !ok {
			return
		}
		pub, err := h.userPublic(r.Context(), user)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, pub)
		return
	}
	needPrivAudit := in.Role != nil || in.Disabled != nil || in.Password != nil || firebasePresent
	var before User
	if needPrivAudit {
		var err error
		before, err = h.repo.GetUser(r.Context(), id)
		if err != nil {
			failUserWrite(w, err)
			return
		}
	}
	updated, err := h.repo.UpdateUser(r.Context(), id, UserPatch{
		DisplayName:        in.DisplayName,
		Role:               in.Role,
		Disabled:           in.Disabled,
		Password:           in.Password,
		FirebaseUIDPresent: firebasePresent,
		FirebaseUID:        firebaseUID,
	}, actor.ID)
	if err != nil {
		failUserWrite(w, err)
		return
	}
	if needPrivAudit {
		auditUserUpdateIfNeeded(actor.ID, clientIP(r), before, updated, in.Role != nil, in.Disabled != nil, in.Password != nil, firebasePresent)
	}
	if in.Password != nil {
		persistPasswordChangeAudit(r.Context(), h.repo, actor.ID, updated.ID, clientIP(r))
	}
	pub, err := h.userPublic(r.Context(), updated)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, pub)
}

func failUserWrite(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidUserInput):
		reply(w, 400, map[string]string{"message": msgUserInvalid})
	case errors.Is(err, ErrPasswordEqualsEdgeBasic):
		reply(w, 400, map[string]string{"message": msgPasswordEqualsEdgeBasic})
	case errors.Is(err, ErrCurrentPassword):
		reply(w, 401, map[string]string{"message": msgCurrentPassword})
	case errors.Is(err, ErrLoginNameTaken):
		reply(w, 409, map[string]string{"message": msgLoginTaken})
	case errors.Is(err, ErrLastAdmin):
		reply(w, 400, map[string]string{"message": msgLastAdmin})
	case errors.Is(err, ErrSelfDisable):
		reply(w, 400, map[string]string{"message": msgSelfDisable})
	case errors.Is(err, ErrNotFound):
		reply(w, 404, map[string]string{"message": "ユーザーが見つかりません。"})
	default:
		fail(w, err)
	}
}

// parseOptionalFirebaseUID: omit → (false,nil,true); null → (true,nil,true); string → (true,&s,true); bad → (_,_,false).
func parseOptionalFirebaseUID(raw json.RawMessage) (present bool, value *string, ok bool) {
	if len(raw) == 0 {
		return false, nil, true
	}
	if string(raw) == "null" {
		return true, nil, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return false, nil, false
	}
	return true, &s, true
}

// registerUserRoutes registers the user management routes.
func registerUserRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/users", h.listUsers)
	mux.HandleFunc("POST /api/users", h.createUser)
	mux.HandleFunc("PATCH /api/users/{id}", h.patchUser)
}
