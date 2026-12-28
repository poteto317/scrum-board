package kanban

import (
	"slices"
	"testing"
)

func TestMySQLHiddenChatModels(t *testing.T) {
	ctx := t.Context()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustExec(t, r.DB, "INSERT INTO users(id,login_name,display_name,password_hash,role) VALUES (44601,'model-a','A','unused','member'),(44602,'model-b','B','unused','member')")
	mustExec(t, r.DB, "ALTER TABLE users DROP COLUMN hidden_chat_models")
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	check := func(id int64, want []ChatModelID) {
		t.Helper()
		got, err := r.HiddenChatModels(ctx, id)
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(id, got, err)
		}
	}
	check(44601, nil)
	hidden := []ChatModelID{{Provider: "claude", Model: "a"}, {Provider: "openai", Model: "b"}}
	if err := r.SetHiddenChatModels(ctx, 44601, hidden); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	check(44601, hidden)
	check(44602, nil)
	if err := r.SetHiddenChatModels(ctx, 44601, nil); err != nil {
		t.Fatal(err)
	}
	check(44601, nil)
}
