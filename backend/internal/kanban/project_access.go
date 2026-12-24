package kanban

import (
	"context"
	"fmt"
	"maps"
	"slices"
)

// projectAccess is the set of projects a caller may use. The zero value allows none, so a caller
// whose projects were never read is refused.
type projectAccess struct {
	all bool
	ids map[int64]struct{}
}

func allProjects() projectAccess { return projectAccess{all: true} }

func someProjects(ids []int64) projectAccess {
	a := projectAccess{ids: make(map[int64]struct{}, len(ids))}
	for _, id := range ids {
		a.ids[id] = struct{}{}
	}
	return a
}

func (a projectAccess) allows(id int64) bool {
	if id <= 0 {
		return false
	}
	_, member := a.ids[id]
	return a.all || member
}

// filter returns the projects a allows, in the same order, and leaves projects as it is.
func (a projectAccess) filter(projects []Project) []Project {
	return slices.DeleteFunc(slices.Clone(projects), func(p Project) bool { return !a.allows(p.ID) })
}

// sortedIDs lists the projects of a caller that is limited to some. It is empty when all is set.
func (a projectAccess) sortedIDs() []int64 {
	return slices.Sorted(maps.Keys(a.ids))
}

// key is a comparable form of a.
func (a projectAccess) key() string {
	if a.all {
		return "all"
	}
	return fmt.Sprint(a.sortedIDs())
}

// projects are the projects of u: every one for an admin, otherwise those u is a member of.
func (u User) projects() projectAccess {
	if u.Role == RoleAdmin {
		return allProjects()
	}
	return u.memberOf
}

func (u User) canAccessProject(id int64) bool { return u.projects().allows(id) }

func (p Project) createdBy(userID int64) bool {
	return p.CreatedByUserID != nil && *p.CreatedByUserID == userID
}

// canManageProject reports whether u may change the members of p and delete it. The creator of p is
// always a member of it.
func (u User) canManageProject(p Project) bool {
	return u.Role == RoleAdmin || p.createdBy(u.ID)
}

const projectAccessKey ctxKey = 3

func withProjectAccess(ctx context.Context, a projectAccess) context.Context {
	return context.WithValue(ctx, projectAccessKey, a)
}

// projectAccessFrom returns the projects the work of ctx may use. NewHandler puts an empty set in
// every request and authentication widens it, so a route that forgets is refused. Only work that
// never came through HTTP (migrations at startup, cmd/ tools) has no set; it may use every project.
func projectAccessFrom(ctx context.Context) projectAccess {
	if a, ok := ctx.Value(projectAccessKey).(projectAccess); ok {
		return a
	}
	return allProjects()
}
