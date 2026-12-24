package kanban

import "testing"

func TestApplyViewerACLFlags(t *testing.T) {
	creatorID := int64(10)
	member := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1})}
	st := ItemACLState{
			ProjectID: 1,
		ViewAccess:      ViewAccessRestricted,
		EditAccess:      EditAccessRestricted,
		CreatedByUserID: &creatorID,
		EditUserIDs:     []int64{2},
	}
	it := Item{}
	applyViewerACLFlags(&it, st, member)
	if !it.ViewerCanEdit || it.ViewerCanManage || it.ACL != nil {
		t.Fatalf("allowlisted editor: canEdit=%v canManage=%v acl=%v", it.ViewerCanEdit, it.ViewerCanManage, it.ACL)
	}
	admin := &User{ID: 1, Role: RoleAdmin}
	applyViewerACLFlags(&it, st, admin)
	if !it.ViewerCanEdit || !it.ViewerCanManage || it.ACL == nil {
		t.Fatalf("admin should manage with acl")
	}
}

func TestCanViewEditManageMatrix(t *testing.T) {
	creatorID := int64(10)
	stateOpen := ItemACLState{ProjectID: 1, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: &creatorID}
	statePublic := ItemACLState{ProjectID: 1, ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen, CreatedByUserID: &creatorID}
	stateRest := ItemACLState{
			ProjectID: 1,
		ViewAccess: ViewAccessRestricted, EditAccess: EditAccessRestricted, CreatedByUserID: &creatorID,
		ViewUserIDs: []int64{2}, EditUserIDs: []int64{3},
	}

	admin := &User{ID: 1, Role: RoleAdmin}
	member := &User{ID: 99, Role: RoleMember, memberOf: someProjects([]int64{1})}
	viewer := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1})}
	editor := &User{ID: 3, Role: RoleMember, memberOf: someProjects([]int64{1})}
	creator := &User{ID: creatorID, Role: RoleMember, memberOf: someProjects([]int64{1})}
	disabledViewer := &User{ID: 2, Role: RoleMember, memberOf: someProjects([]int64{1}), Disabled: true}

	outside := &User{ID: 99, Role: RoleMember, memberOf: someProjects([]int64{2})}
	outsideEditor := &User{ID: 3, Role: RoleMember}
	outsideCreator := &User{ID: creatorID, Role: RoleMember, memberOf: someProjects([]int64{2})}

	cases := []struct {
		name           string
		state          ItemACLState
		user           *User
		wantView       bool
		wantEdit       bool
		wantManage     bool
	}{
		{"anon public", statePublic, nil, false, false, false},
		{"outside the project, public", statePublic, outside, false, false, false},
		{"outside the project, listed editor", stateRest, outsideEditor, false, false, false},
		{"outside the project, creator", stateOpen, outsideCreator, false, false, false},
		{"item without a project", ItemACLState{ViewAccess: ViewAccessPublic}, admin, false, false, false},
		{"anon open", stateOpen, nil, false, false, false},
		{"anon restricted", stateRest, nil, false, false, false},
		{"member open", stateOpen, member, true, true, false},
		{"admin open", stateOpen, admin, true, true, true},
		{"creator open", stateOpen, creator, true, true, true},
		{"viewer restricted", stateRest, viewer, true, false, false},
		{"editor restricted", stateRest, editor, true, true, false},
		{"outsider restricted", stateRest, member, false, false, false},
		{"admin restricted", stateRest, admin, true, true, true},
		{"creator restricted", stateRest, creator, true, true, true},
		{"disabled allowlisted", stateRest, disabledViewer, false, false, false},
		{"edit-only implies view", ItemACLState{
			ProjectID: 1,
			ViewAccess: ViewAccessRestricted, EditAccess: EditAccessRestricted, CreatedByUserID: &creatorID,
			EditUserIDs: []int64{3},
		}, editor, true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanView(tc.state, tc.user); got != tc.wantView {
				t.Fatalf("CanView=%v want %v", got, tc.wantView)
			}
			if got := CanEdit(tc.state, tc.user); got != tc.wantEdit {
				t.Fatalf("CanEdit=%v want %v", got, tc.wantEdit)
			}
			if got := CanManage(tc.state, tc.user); got != tc.wantManage {
				t.Fatalf("CanManage=%v want %v", got, tc.wantManage)
			}
		})
	}
}

func TestValidateEditAccessRejectsPublic(t *testing.T) {
	if err := ValidateEditAccess(ViewAccessPublic); err == nil {
		t.Fatal("expected error")
	}
}

func TestExistingNullCreatorManageAdminOnly(t *testing.T) {
	st := ItemACLState{ProjectID: 1, ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: nil}
	member := &User{ID: 5, Role: RoleMember, memberOf: someProjects([]int64{1})}
	admin := &User{ID: 1, Role: RoleAdmin}
	if CanManage(st, member) {
		t.Fatal("member must not manage without creator")
	}
	if !CanManage(st, admin) {
		t.Fatal("admin must manage")
	}
}

func TestReplaceItemACLMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	_, member, _ := mysqlToolUsers(t, r)
	ctx := t.Context()
	card, err := r.CreateItem(ctx, ItemInput{Title: "acl", ColumnID: 1})
	if err != nil {
		t.Fatal(err)
	}
	replace := func(id int64, editors []int64) (Item, error) {
		return r.ReplaceItemACL(ctx, id, ViewAccessRestricted, EditAccessRestricted, nil, editors)
	}
	if _, err := replace(card.ID, nil); err != nil {
		t.Fatal(err)
	}
	got, err := replace(card.ID, []int64{member.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.ACL == nil || len(got.ACL.EditUserIDs) != 1 || got.ACL.EditUserIDs[0] != member.ID ||
		len(got.ACL.ViewUserIDs) != 1 || got.ACL.ViewUserIDs[0] != member.ID {
		t.Fatalf("expected editor with view access, got %+v", got.ACL)
	}
	if _, err := replace(-1, nil); err != ErrNotFound {
		t.Fatalf("missing item: %v", err)
	}
	mustExec(t, r.DB, "UPDATE items SET archived_at=NOW() WHERE id=?", card.ID)
	if _, err := replace(card.ID, nil); err != ErrNotFound {
		t.Fatalf("archived item: %v", err)
	}
	mustExec(t, r.DB, "UPDATE items SET archived_at=NULL, deleted_at=NOW() WHERE id=?", card.ID)
	if _, err := replace(card.ID, nil); err != ErrNotFound {
		t.Fatalf("deleted item: %v", err)
	}
}
