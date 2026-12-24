package kanban

import "testing"

func TestHeaderMenuMySQLCorruptJSONDoesNotOverwrite(t *testing.T) {
	db := mysqlTestDB(t, "")
	repo := MySQLRepository{DB: db}
	admin, ctx := adminContext(t, repo)
	_, err := db.ExecContext(ctx, `
INSERT INTO user_header_menus (user_id, project_id, payload)
VALUES (?, 1, CAST(? AS JSON))`, admin.ID, `"oops"`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetHeaderMenu(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	empty := emptyWorkspaceHeaderMenu()
	if !workspaceHeaderMenuEqual(got, empty) {
		t.Fatalf("corrupt → empty×3, got %+v", got)
	}
	var raw []byte
	if err = db.QueryRowContext(ctx, `SELECT payload FROM user_header_menus WHERE user_id = ? AND project_id = 1`, admin.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"oops"` {
		t.Fatalf("row should remain untouched, raw=%s", raw)
	}
}

func TestHeaderMenuMySQLPutGet(t *testing.T) {
	db := mysqlTestDB(t, "")
	repo := MySQLRepository{DB: db}
	_, ctx := adminContext(t, repo)
	out, err := repo.PutHeaderMenu(ctx, 1, WorkspaceHeaderMenu{
		Board:      PageHeaderMenu{HiddenIDs: []string{}},
		Backlog:    PageHeaderMenu{HiddenIDs: []string{"open_trash", "open_trash"}},
		ItemDetail: PageHeaderMenu{HiddenIDs: []string{"item_favorite"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Backlog.HiddenIDs) != 1 || out.Backlog.HiddenIDs[0] != "open_trash" {
		t.Fatalf("deduped put %+v", out.Backlog)
	}
	got, err := repo.GetHeaderMenu(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Backlog.HiddenIDs) != 1 || got.Backlog.HiddenIDs[0] != "open_trash" {
		t.Fatalf("get backlog %+v", got.Backlog)
	}
	if len(got.ItemDetail.HiddenIDs) != 1 || got.ItemDetail.HiddenIDs[0] != "item_favorite" {
		t.Fatalf("get itemDetail %+v", got.ItemDetail)
	}
}
