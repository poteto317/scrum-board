package kanban

// 列の移動に伴う done_at などの副作用と、完了列（Done・Close）の扱いを固定する特性テスト（実 MySQL）。

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

// pastDoneAt is a done_at no operation under test can produce, so "kept" differs from "rewritten".
var pastDoneAt = time.Date(2020, 1, 2, 3, 4, 5, 6000, time.UTC)

type transitionFixture struct {
	db      *sql.DB
	repo    MySQLRepository
	columns map[string]int64
}

// newTransitionFixture rebuilds the disposable database with Todo, Doing, Done and Close and no items.
func newTransitionFixture(t *testing.T) transitionFixture {
	t.Helper()
	db := mysqlTestDB(t, "")
	f := transitionFixture{db: db, repo: MySQLRepository{DB: db}, columns: map[string]int64{"Todo": 1, "Doing": 2, "Done": 3}}
	closeColumn, err := f.repo.CreateColumn(context.Background(), "Close")
	if err != nil {
		t.Fatal(err)
	}
	f.columns["Close"] = closeColumn.ID
	// The seed item sits in Todo and would shift the positions the tests read.
	if err = f.repo.DeleteItem(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f transitionFixture) create(t *testing.T, column, title string) Item {
	t.Helper()
	item, err := f.repo.CreateItem(context.Background(), ItemInput{ColumnID: f.columns[column], Title: title, Assignee: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func (f transitionFixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func (f transitionFixture) doneAt(t *testing.T, id int64) *time.Time {
	t.Helper()
	var at sql.NullTime
	if err := f.db.QueryRow("SELECT done_at FROM items WHERE id=?", id).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if !at.Valid {
		return nil
	}
	u := at.Time.UTC()
	return &u
}

func (f transitionFixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f transitionFixture) livingIDs(t *testing.T, column string) []int64 {
	t.Helper()
	rows, err := f.db.Query("SELECT id FROM items WHERE column_id=? AND project_id=1 AND deleted_at IS NULL AND archived_at IS NULL ORDER BY position, id", f.columns[column])
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	// ReorderItems rejects a nil ItemIDs, so an empty column stays an empty slice.
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

// verifiedNode links the items to a new roadmap node and marks it verified.
func (f transitionFixture) verifiedNode(t *testing.T, numbers ...int64) int64 {
	t.Helper()
	node, err := f.repo.CreateRoadmapNode(context.Background(), 1, RoadmapNodeInput{Title: "目標"})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.repo.ReplaceRoadmapNodeItems(context.Background(), 1, node.ID, numbers); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE roadmap_nodes SET verified_at=? WHERE id=?", pastDoneAt, node.ID)
	return node.ID
}

const (
	doneAtKept    = "kept"
	doneAtCleared = "cleared"
	doneAtStamped = "stamped"
)

func requireDoneAt(t *testing.T, got *time.Time, want string, started time.Time) {
	t.Helper()
	switch want {
	case doneAtKept:
		if got == nil || !got.Equal(pastDoneAt) {
			t.Fatalf("done_at = %v, want the previous %v", got, pastDoneAt)
		}
	case doneAtCleared:
		if got != nil {
			t.Fatalf("done_at = %v, want NULL", got)
		}
	case doneAtStamped:
		if got == nil || got.Before(started) {
			t.Fatalf("done_at = %v, want at or after %v", got, started)
		}
	default:
		t.Fatalf("unknown expectation %q", want)
	}
}

func operationStart() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func TestMySQLColumnTransitionTable(t *testing.T) {
	transitions := []struct{ from, to, doneAt string }{
		{"Todo", "Doing", doneAtCleared},
		{"Todo", "Done", doneAtStamped},
		{"Todo", "Close", doneAtStamped},
		{"Doing", "Todo", doneAtCleared},
		{"Doing", "Done", doneAtStamped},
		{"Doing", "Close", doneAtStamped},
		{"Done", "Todo", doneAtCleared},
		{"Done", "Doing", doneAtCleared},
		{"Done", "Close", doneAtKept},
		{"Close", "Todo", doneAtCleared},
		{"Close", "Doing", doneAtCleared},
		{"Close", "Done", doneAtKept},
	}
	ctx := context.Background()
	paths := map[string]func(t *testing.T, f transitionFixture, id int64, from, to string){
		"UpdateItem": func(t *testing.T, f transitionFixture, id int64, _, to string) {
			columnID := f.columns[to]
			if _, err := f.repo.UpdateItem(ctx, id, ItemPatch{ColumnID: &columnID}); err != nil {
				t.Fatal(err)
			}
		},
		"ReorderItems": func(t *testing.T, f transitionFixture, id int64, from, to string) {
			source := []int64{}
			for _, other := range f.livingIDs(t, from) {
				if other != id {
					source = append(source, other)
				}
			}
			orders := []ItemColumnOrder{
				{ColumnID: f.columns[from], ItemIDs: source},
				{ColumnID: f.columns[to], ItemIDs: append(f.livingIDs(t, to), id)},
			}
			if _, err := f.repo.ReorderItems(ctx, orders); err != nil {
				t.Fatal(err)
			}
		},
	}
	for path, move := range paths {
		for _, tr := range transitions {
			t.Run(path+"/"+tr.from+"_to_"+tr.to, func(t *testing.T) {
				f := newTransitionFixture(t)
				target := f.create(t, tr.from, "対象")
				rest := f.create(t, tr.from, "残り")
				var companion Item
				for _, name := range []string{"Todo", "Doing", "Close"} {
					if name != tr.from && name != tr.to {
						// A linked item outside Done, so that any change to the target must unverify the node.
						companion = f.create(t, name, "同じ目標の未完了")
						break
					}
				}
				f.exec(t, "UPDATE items SET done_at=? WHERE id=?", pastDoneAt, target.ID)
				node := f.verifiedNode(t, target.Number, companion.Number)
				history := f.count(t, "SELECT COUNT(*) FROM item_history WHERE item_id=?", target.ID)

				started := operationStart()
				move(t, f, target.ID, tr.from, tr.to)

				requireDoneAt(t, f.doneAt(t, target.ID), tr.doneAt, started)
				if n := f.count(t, "SELECT COUNT(*) FROM roadmap_nodes WHERE id=? AND verified_at IS NULL", node); n != 1 {
					t.Fatal("roadmap node stayed verified")
				}
				if n := f.count(t, "SELECT COUNT(*) FROM item_history WHERE item_id=?", target.ID); n != history+1 {
					t.Fatalf("history rows = %d, want %d", n, history+1)
				}
				if n := f.count(t, "SELECT position FROM items WHERE id=?", rest.ID); n != 0 {
					t.Fatalf("remaining item position = %d, want 0", n)
				}
			})
		}
	}
}

func TestMySQLDoneAtOnCreate(t *testing.T) {
	f := newTransitionFixture(t)
	for column, want := range map[string]string{"Todo": doneAtCleared, "Doing": doneAtCleared, "Done": doneAtStamped, "Close": doneAtStamped} {
		t.Run(column, func(t *testing.T) {
			started := operationStart()
			item := f.create(t, column, column)
			requireDoneAt(t, f.doneAt(t, item.ID), want, started)
		})
	}
}

func TestMySQLDoneAtOnRestore(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct{ column, doneAt string }{
		{"Todo", doneAtCleared}, {"Doing", doneAtCleared}, {"Done", doneAtKept}, {"Close", doneAtKept},
	} {
		t.Run(tt.column, func(t *testing.T) {
			f := newTransitionFixture(t)
			item := f.create(t, tt.column, "復元")
			if err := f.repo.DeleteItem(ctx, item.ID); err != nil {
				t.Fatal(err)
			}
			f.exec(t, "UPDATE items SET done_at=? WHERE id=?", pastDoneAt, item.ID)
			restored, err := f.repo.RestoreItem(ctx, item.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if restored.ColumnID != f.columns[tt.column] {
				t.Fatalf("column = %d, want %d", restored.ColumnID, f.columns[tt.column])
			}
			requireDoneAt(t, f.doneAt(t, item.ID), tt.doneAt, time.Time{})
		})
	}
	t.Run("column_removed", func(t *testing.T) {
		f := newTransitionFixture(t)
		item := f.create(t, "Done", "列が消えた")
		if err := f.repo.DeleteItem(ctx, item.ID); err != nil {
			t.Fatal(err)
		}
		// FOREIGN_KEY_CHECKS is a session variable: set, update and restore on one connection.
		conn, err := f.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if _, err = conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS=0"); err != nil {
			t.Fatal(err)
		}
		if _, err = conn.ExecContext(ctx, "UPDATE items SET column_id=999999, done_at=? WHERE id=?", pastDoneAt, item.ID); err != nil {
			t.Fatal(err)
		}
		if _, err = conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS=1"); err != nil {
			t.Fatal(err)
		}
		restored, err := f.repo.RestoreItem(ctx, item.ID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if restored.ColumnID != f.columns["Todo"] {
			t.Fatalf("column = %d, want Todo", restored.ColumnID)
		}
		requireDoneAt(t, f.doneAt(t, item.ID), doneAtCleared, time.Time{})
	})
}

func TestMySQLDoneAtOnUnarchive(t *testing.T) {
	for _, column := range []string{"Done", "Close"} {
		t.Run(column, func(t *testing.T) {
			f := newTransitionFixture(t)
			item := f.create(t, column, "解除")
			f.exec(t, "UPDATE items SET done_at=?, archived_at=? WHERE id=?", pastDoneAt, pastDoneAt, item.ID)
			started := operationStart()
			restored, err := f.repo.RestoreArchivedItem(context.Background(), item.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if restored.ColumnID != f.columns[column] {
				t.Fatalf("column = %d, want %d", restored.ColumnID, f.columns[column])
			}
			requireDoneAt(t, f.doneAt(t, item.ID), doneAtStamped, started)
		})
	}
}

func TestMySQLWeeklyReportSuggestionsFinishedColumnsOnly(t *testing.T) {
	f := newTransitionFixture(t)
	weekStart := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	inWeek := weekStart.Add(48 * time.Hour)
	want := map[int64]bool{}
	for _, column := range []string{"Done", "Close", "Doing"} {
		item := f.create(t, column, column)
		f.exec(t, "UPDATE items SET done_at=?, updated_at=? WHERE id=?", inWeek, inWeek, item.ID)
		if column != "Doing" {
			want[item.Number] = true
		}
	}
	got, err := f.repo.ListWeeklyReportSuggestions(context.Background(), User{ID: 1, LoginName: "admin", DisplayName: "admin", Role: RoleAdmin}, weekStart)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("suggestions = %+v, want items %v", got, want)
	}
	for _, suggestion := range got {
		if !want[suggestion.Number] {
			t.Fatalf("unexpected suggestion %+v", suggestion)
		}
	}
}
