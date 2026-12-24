package kanban

import (
	"slices"
	"testing"
)

func roadmapTestLink(id, number int64, column string) RoadmapItemLink {
	return RoadmapItemLink{ItemID: id, Number: number, Title: "item", ColumnName: column}
}

func TestBuildRoadmapNode(t *testing.T) {
	i64 := func(v int64) *int64 { return &v }
	admin := &User{ID: 1, Role: RoleAdmin}
	creator := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1})}
	listed := &User{ID: 3, Role: RoleMember, memberOf: someProjects([]int64{1})}
	editListed := &User{ID: 4, Role: RoleMember, memberOf: someProjects([]int64{1})}
	other := &User{ID: 5, Role: RoleMember, memberOf: someProjects([]int64{1})}
	disabled := &User{ID: 6, Role: RoleMember, memberOf: someProjects([]int64{1}), Disabled: true}

	restricted := Item{ID: 10, ProjectID: 1, ViewAccess: ViewAccessRestricted, EditAccess: EditAccessOpen, CreatedByUserID: i64(2)}
	open := Item{ID: 10, ProjectID: 1, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen}
	public := Item{ID: 10, ProjectID: 1, ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen}
	aclBoth := map[int64]ItemACL{10: {ViewUserIDs: []int64{3}, EditUserIDs: []int64{4}}}

	cases := []struct {
		name       string
		link       RoadmapItemLink
		items      map[int64]Item
		acl        map[int64]ItemACL
		user       *User
		wantShown  bool
		wantStatus RoadmapNodeStatus
	}{
		{"open item, logged-in viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: open}, nil, other, true, RoadmapStatusItemsDone},
		{"open item, anonymous viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: open}, nil, nil, false, RoadmapStatusIncomplete},
		{"public item, anonymous viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: public}, nil, nil, false, RoadmapStatusIncomplete},
		{"open item, disabled viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: open}, nil, disabled, false, RoadmapStatusIncomplete},
		{"restricted without list, other viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, nil, other, false, RoadmapStatusIncomplete},
		{"restricted without list, admin", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, nil, admin, true, RoadmapStatusItemsDone},
		{"restricted without list, creator", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, nil, creator, true, RoadmapStatusItemsDone},
		{"restricted, view-listed viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, aclBoth, listed, true, RoadmapStatusItemsDone},
		{"restricted, edit-listed viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, aclBoth, editListed, true, RoadmapStatusItemsDone},
		{"restricted, unlisted viewer", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: restricted}, aclBoth, other, false, RoadmapStatusIncomplete},
		{"empty view_access reads as open", roadmapTestLink(10, 7, "Done"), map[int64]Item{10: {ID: 10, ProjectID: 1}}, nil, other, true, RoadmapStatusItemsDone},
		{"item missing from the batch (deleted)", roadmapTestLink(10, 7, "Done"), map[int64]Item{}, nil, admin, false, RoadmapStatusIncomplete},
		{"not done column", roadmapTestLink(10, 7, "Doing"), map[int64]Item{10: open}, nil, other, true, RoadmapStatusIncomplete},
		{"close column does not reach the objective", roadmapTestLink(10, 7, "Close"), map[int64]Item{10: open}, nil, other, true, RoadmapStatusIncomplete},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node := buildRoadmapNode(RoadmapNodeRecord{ID: 1, Title: "n"}, []RoadmapItemLink{tc.link}, tc.items, tc.acl, tc.user)
			if node.Status != tc.wantStatus {
				t.Fatalf("status=%q want %q", node.Status, tc.wantStatus)
			}
			shown := len(node.Items) == 1
			if shown != tc.wantShown {
				t.Fatalf("items=%+v wantShown=%v", node.Items, tc.wantShown)
			}
			if node.Items == nil {
				t.Fatal("Items must be an empty slice, not nil")
			}
		})
	}

	t.Run("trashed and archived links are never shown or counted as done", func(t *testing.T) {
		trashed := roadmapTestLink(10, 7, "Done")
		trashed.Deleted = true
		archived := roadmapTestLink(11, 8, "Done")
		archived.Archived = true
		items := map[int64]Item{10: open, 11: {ID: 11, ProjectID: 1, ViewAccess: ViewAccessOpen}}
		node := buildRoadmapNode(RoadmapNodeRecord{ID: 1}, []RoadmapItemLink{trashed, archived}, items, nil, other)
		if len(node.Items) != 0 || node.Status != RoadmapStatusIncomplete {
			t.Fatalf("node=%+v", node)
		}
	})

	t.Run("no links is incomplete with an empty list", func(t *testing.T) {
		node := buildRoadmapNode(RoadmapNodeRecord{ID: 1}, nil, nil, nil, other)
		if node.Status != RoadmapStatusIncomplete || node.Items == nil || len(node.Items) != 0 {
			t.Fatalf("node=%+v", node)
		}
	})

	t.Run("items keep the link order", func(t *testing.T) {
		links := []RoadmapItemLink{roadmapTestLink(10, 1, "Done"), roadmapTestLink(11, 2, "Done"), roadmapTestLink(12, 3, "Done")}
		items := map[int64]Item{10: open, 11: {ID: 11, ProjectID: 1, ViewAccess: ViewAccessOpen}, 12: {ID: 12, ProjectID: 1, ViewAccess: ViewAccessOpen}}
		node := buildRoadmapNode(RoadmapNodeRecord{ID: 1}, links, items, nil, other)
		var numbers []int64
		for _, it := range node.Items {
			numbers = append(numbers, it.Number)
		}
		if !slices.Equal(numbers, []int64{1, 2, 3}) {
			t.Fatalf("numbers=%v", numbers)
		}
	})
}
