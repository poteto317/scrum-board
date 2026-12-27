package kanban

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestMySQLItemAIHistory(t *testing.T) {
	ctx := t.Context()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	other := must(r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "other"}))(t)
	item := must(r.CreateItem(ctx, ItemInput{ColumnID: 1, Title: "target"}))(t)
	if err := r.AppendAITurn(ctx, other.ID, "keep", "answer", 0, 0); err != nil {
		t.Fatal(err)
	}
	mustExec(t, r.DB, "UPDATE item_ai_messages SET created_at='2000-01-01' WHERE item_id=?", other.ID)
	keep := must(r.ListAIMessages(ctx, other.ID))(t)
	if len(keep) != 2 || keep[1].InputTokens != nil || keep[1].OutputTokens != nil {
		t.Fatalf("zero tokens should be NULL: %+v", keep)
	}

	for i := 0; i < 100; i++ {
		if err := r.AppendAITurn(ctx, item.ID, fmt.Sprintf("q%d", i), fmt.Sprintf("a%d", i), 3, 7); err != nil {
			t.Fatal(err)
		}
	}
	// Make the second turn oldest within the item. Break ties within each turn by ID.
	mustExec(t, r.DB, `UPDATE item_ai_messages SET created_at =
		CASE WHEN body IN ('q1','a1') THEN '2001-01-01' ELSE '2002-01-01' END WHERE item_id=?`, item.ID)
	full := must(r.ListAIMessages(ctx, item.ID))(t)
	if len(full) != 200 {
		t.Fatalf("at capacity: got %d messages, want 200", len(full))
	}
	for i := 0; i < 100; i++ {
		n := i
		if i < 2 {
			n = 1 - i
		}
		q, a := full[2*i], full[2*i+1]
		if q.ItemID != item.ID || q.Role != AIRoleUser || q.Body != fmt.Sprintf("q%d", n) ||
			q.InputTokens != nil || q.OutputTokens != nil {
			t.Fatalf("question %d: %+v", n, q)
		}
		if a.ItemID != item.ID || a.Role != AIRoleAssistant || a.Body != fmt.Sprintf("a%d", n) ||
			a.InputTokens == nil || *a.InputTokens != 3 || a.OutputTokens == nil || *a.OutputTokens != 7 {
			t.Fatalf("answer %d: %+v", n, a)
		}
	}

	t.Run("failed answer rolls back both trim and question", func(t *testing.T) {
		mustExec(t, r.DB, `CREATE TRIGGER reject_item_answer BEFORE INSERT ON item_ai_messages
			FOR EACH ROW BEGIN
				IF NEW.role='assistant' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='forced answer failure'; END IF;
			END`)
		t.Cleanup(func() { mustExec(t, r.DB, "DROP TRIGGER reject_item_answer") })
		err := r.AppendAITurn(t.Context(), item.ID, "discard", "reject", 1, 2)
		if err == nil || !strings.Contains(err.Error(), "forced answer failure") {
			t.Fatalf("want forced answer failure, got %v", err)
		}
		if got := must(r.ListAIMessages(t.Context(), item.ID))(t); !reflect.DeepEqual(got, full) {
			t.Fatal("failed turn changed the stored history")
		}
	})

	if err := r.AppendAITurn(ctx, item.ID, "latest", "reply", 0, 5); err != nil {
		t.Fatal(err)
	}
	got := must(r.ListAIMessages(ctx, item.ID))(t)
	if len(got) != 200 || !reflect.DeepEqual(got[:198], full[2:]) {
		t.Fatal("overflow should remove only the oldest turn")
	}
	if got[198].Body != "latest" || got[199].Body != "reply" ||
		got[199].InputTokens != nil || got[199].OutputTokens == nil || *got[199].OutputTokens != 5 {
		t.Fatalf("latest turn: %+v", got[198:])
	}
	if err := r.ClearAIMessages(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	if left := must(r.ListAIMessages(ctx, item.ID))(t); len(left) != 0 {
		t.Fatalf("clear left %d messages", len(left))
	}
	if left := must(r.ListAIMessages(ctx, other.ID))(t); !reflect.DeepEqual(left, keep) {
		t.Fatal("another item's history changed")
	}
}
