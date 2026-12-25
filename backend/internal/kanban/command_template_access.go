package kanban

import (
	"context"
	"net/http"
)

// seesCommandTemplates answers whether the caller may see the command templates. Admins wrote them for
// their team: themselves and the members of their projects. The person decides, not the project of an item.
func (h handler) seesCommandTemplates(r *http.Request) (bool, error) {
	u, ok := CurrentUser(r.Context())
	if !ok || callerOnTrial(r) {
		return false, nil
	}
	if u.Role == RoleAdmin {
		return true, nil
	}
	return h.repo.UserInAdminProject(r.Context(), u.ID)
}

// UserInAdminProject answers whether the user is a member of a project of an admin.
func (r MySQLRepository) UserInAdminProject(ctx context.Context, userID int64) (bool, error) {
	var sees bool
	err := r.DB.QueryRowContext(ctx, `
SELECT EXISTS (SELECT 1 FROM project_members m JOIN projects p ON p.id = m.project_id
                WHERE m.user_id = ? AND NOT `+memberCreatedProjectSQL+`)`, userID).Scan(&sees)
	return sees, err
}
