package kanban

import "context"

// Which projects are not of an admin, and whom the limits of the contents of a project and of the
// attachments of a person are for.

// limitedCaller answers whether the limits are for the caller of ctx: everyone but admins, jobs included.
func limitedCaller(ctx context.Context) bool {
	u, ok := CurrentUser(ctx)
	return !ok || u.Role != RoleAdmin
}

// withoutUser is ctx for a job: whoever starts it, it acts for nobody.
func withoutUser(ctx context.Context) context.Context {
	return context.WithValue(ctx, currentUserKey, nil)
}

// memberCreatedProjectSQL is the condition that the project p was created by someone who is not an admin now. A
// project without a creator is older than members, when only admins had projects.
const memberCreatedProjectSQL = `EXISTS (SELECT 1 FROM users creator WHERE creator.id = p.created_by_user_id AND creator.role <> '` + RoleAdmin + `')`

// limitedProjectSQL is the condition that the limits are for the project p.
const limitedProjectSQL = memberCreatedProjectSQL

// limitsApply answers whether the limits are for the caller of ctx in the project.
func limitsApply(ctx context.Context, q backlogRowQuerier, projectID int64) (bool, error) {
	if !limitedCaller(ctx) {
		return false, nil
	}
	var limited bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects p WHERE p.id = ? AND `+limitedProjectSQL+`)`, projectID).Scan(&limited)
	return limited, err
}
