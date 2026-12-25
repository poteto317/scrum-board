package kanban

import (
	"strings"
	"testing"
)

func TestProjectAccess(t *testing.T) {
	except := someProjects([]int64{3, 2}).ids
	for name, tc := range map[string]struct {
		access  projectAccess
		allowed []int64
		refused []int64
		key     string
	}{
		"nothing":        {projectAccess{}, nil, []int64{-1, 0, 1}, "[]"},
		"all":            {allProjects(), []int64{1, 2, 3}, []int64{-1, 0}, "all"},
		"all but some":   {projectAccess{all: true, except: except}, []int64{1, 4}, []int64{-1, 0, 2, 3}, "all but [2 3]"},
		"some":           {someProjects([]int64{2, 1}), []int64{1, 2}, []int64{-1, 0, 3}, "[1 2]"},
		"admin":          {User{Role: RoleAdmin}.projects(), []int64{1}, []int64{0}, "all"},
		"admin, trials":  {User{Role: RoleAdmin, trialProjects: except}.projects(), []int64{1}, []int64{2, 3}, "all but [2 3]"},
		"member, hidden": {User{Role: RoleMember, trialProjects: except}.projects(), nil, []int64{1, 2}, "[]"},
	} {
		for _, id := range tc.allowed {
			if !tc.access.allows(id) {
				t.Errorf("%s: %d is refused", name, id)
			}
		}
		for _, id := range tc.refused {
			if tc.access.allows(id) {
				t.Errorf("%s: %d is allowed", name, id)
			}
		}
		if got := tc.access.key(); got != tc.key {
			t.Errorf("%s: key %q, want %q", name, got, tc.key)
		}
	}
}

func TestItemSearchViewSQLLeavesTrialsOut(t *testing.T) {
	all, args := itemSearchViewSQL(ItemSearchViewer{Admin: true, Projects: allProjects()})
	if len(args) != 0 {
		t.Fatalf("%q %v", all, args)
	}
	got, args := itemSearchViewSQL(ItemSearchViewer{Admin: true, Projects: projectAccess{all: true, except: someProjects([]int64{3, 2}).ids}})
	if want := "(c.project_id NOT IN (?,?) AND " + strings.TrimPrefix(all, "("); got != want || len(args) != 2 || args[0] != int64(2) || args[1] != int64(3) {
		t.Errorf("%q %v, without trials %q", got, args, all)
	}
}
