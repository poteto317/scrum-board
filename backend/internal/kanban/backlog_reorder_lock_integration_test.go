package kanban

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"
)

// seedReorderCards returns n active backlog cards (the seed card plus created ones) in backlog order.
func seedReorderCards(t *testing.T, r MySQLRepository, n int) []int64 {
	t.Helper()
	ids := seedActiveBacklogCards(t, r, n)
	cards, err := r.Backlog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != len(ids) {
		t.Fatalf("seeded %d cards, backlog has %d", len(ids), len(cards))
	}
	out := make([]int64, len(cards))
	for i, c := range cards {
		out[i] = c.ID
	}
	return out
}

func rowLockWaits(t *testing.T, db *sql.DB) int {
	t.Helper()
	var name string
	var waits int
	if err := db.QueryRow("SHOW GLOBAL STATUS LIKE 'Innodb_row_lock_current_waits'").Scan(&name, &waits); err != nil {
		t.Fatal(err)
	}
	return waits
}

// holdCardRowLock opens a transaction that row-locks one card with FOR UPDATE and never takes the all-columns lock,
// like a writer that edits only that card's title. The returned func releases it (idempotent).
func holdCardRowLock(t *testing.T, db *sql.DB, id int64) (release func()) {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var locked int64
	if err = tx.QueryRow("SELECT id FROM items WHERE id=? FOR UPDATE", id).Scan(&locked); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	done := false
	release = func() {
		if !done {
			done = true
			tx.Rollback()
		}
	}
	t.Cleanup(release)
	return release
}

func startReorder(r MySQLRepository, order []int64) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := r.ReorderBacklog(context.Background(), order)
		done <- err
	}()
	return done
}

func backlogPositions(t *testing.T, r MySQLRepository) map[int64]int {
	t.Helper()
	cards, err := r.Backlog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[int64]int{}
	for _, c := range cards {
		out[c.ID] = c.BacklogPosition
	}
	return out
}

// ReorderBacklog returns only the cards whose position changed, in ascending new position, and [] when
// the order is unchanged. The returned positions match what is stored.
func TestMySQLReorderBacklogReturnsChangedCardsOnly(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	ids := seedReorderCards(t, r, 4)

	order := []int64{ids[1], ids[0], ids[2], ids[3]}
	got, err := r.ReorderBacklog(ctx, order)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != ids[1] || got[0].BacklogPosition != 0 || got[1].ID != ids[0] || got[1].BacklogPosition != 1 {
		t.Fatalf("want only %d,%d at positions 0,1; got %+v", ids[1], ids[0], got)
	}
	pos := backlogPositions(t, r)
	for i, id := range order {
		if pos[id] != i {
			t.Fatalf("stored position of %d = %d want %d", id, pos[id], i)
		}
	}

	same, err := r.ReorderBacklog(ctx, order)
	if err != nil {
		t.Fatal(err)
	}
	if same == nil || len(same) != 0 {
		t.Fatalf("unchanged order must return an empty non-nil slice; got %#v", same)
	}
}

// waitForRowLockWait blocks until a statement is waiting on an InnoDB row lock beyond the baseline. It fails when
// done delivers first (the operation finished instead of waiting) or when no wait shows up in time.
func waitForRowLockWait(t *testing.T, db *sql.DB, base int, done <-chan error, what string, release func()) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for rowLockWaits(t, db) <= base {
		select {
		case err := <-done:
			release()
			t.Fatalf("%s finished (err=%v) while the card was row-locked by another transaction", what, err)
		default:
		}
		if time.Now().After(deadline) {
			release()
			<-done
			t.Fatalf("%s never waited on the held card", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func requireStoredOrder(t *testing.T, r MySQLRepository, order []int64) {
	t.Helper()
	pos := backlogPositions(t, r)
	for i, id := range order {
		if pos[id] != i {
			t.Fatalf("stored position of %d = %d want %d", id, pos[id], i)
		}
	}
}

// A card that does not move is never row-locked by a reorder: another transaction holding it must not block the
// reorder (card #316).
func TestMySQLReorderBacklogDoesNotWaitOnUnmovedCard(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ids := seedReorderCards(t, r, 4)

	// Swap the first two; the last card stays where it is.
	order := []int64{ids[1], ids[0], ids[2], ids[3]}
	release := holdCardRowLock(t, r.DB, ids[3])
	done := startReorder(r, order)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		release()
		<-done
		t.Fatal("reorder waited on a card that does not move: the unmoved rows are being row-locked")
	}
	release()
	requireStoredOrder(t, r, order)
}

// A held card that does move makes the reorder wait; it finishes after the release with the requested order stored.
func TestMySQLReorderBacklogWaitsOnMovedCard(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	ids := seedReorderCards(t, r, 4)

	order := []int64{ids[1], ids[0], ids[2], ids[3]}
	release := holdCardRowLock(t, r.DB, ids[0])
	base := rowLockWaits(t, r.DB)
	done := startReorder(r, order)
	waitForRowLockWait(t, r.DB, base, done, "reorder", release)
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reorder did not finish after the lock was released")
	}
	requireStoredOrder(t, r, order)
}

// UpdateItem's title/description-only path takes no all-columns lock and writes every column back, including
// backlog_position, from the read that follows its row lock. While another transaction holds an uncommitted
// backlog_position change on the card, UpdateItem must wait and then write the committed position, not a stale one.
func TestMySQLUpdateItemTitleOnlyKeepsReorderedPosition(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	ids := seedReorderCards(t, r, 3)
	target := ids[0]

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	if _, err = lockColumnRows(ctx, tx); err != nil {
		t.Fatal(err)
	}
	const moved = 2
	if _, err = tx.ExecContext(ctx, "UPDATE items SET backlog_position=?, updated_at=updated_at WHERE id=?", moved, target); err != nil {
		t.Fatal(err)
	}

	newTitle := fmt.Sprintf("renamed-%d", target)
	type result struct {
		item Item
		err  error
	}
	done := make(chan result, 1)
	errDone := make(chan error, 1) // lets waitForRowLockWait notice an early finish
	base := rowLockWaits(t, r.DB)
	go func() {
		it, err := r.UpdateItem(ctx, target, ItemPatch{Title: &newTitle})
		errDone <- err
		done <- result{it, err}
	}()
	// The title-only edit needs no all-columns lock, so the only thing it can wait on is the row lock.
	waitForRowLockWait(t, r.DB, base, errDone, "UpdateItem", func() { tx.Rollback() })
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-done:
		if res.err != nil {
			t.Fatal(res.err)
		}
		if res.item.Title != newTitle || res.item.BacklogPosition != moved {
			t.Fatalf("UpdateItem returned title=%q pos=%d want %q pos=%d", res.item.Title, res.item.BacklogPosition, newTitle, moved)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("UpdateItem did not finish after the lock was released")
	}
	got, err := r.GetItem(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != newTitle || got.BacklogPosition != moved {
		t.Fatalf("stored title=%q pos=%d want %q pos=%d (a stale position overwrote the reorder)", got.Title, got.BacklogPosition, newTitle, moved)
	}
}

// BacklogOrder feeds the reorder handler's hidden-card and edit-right decisions, so its SQL is pinned here: the
// ACL columns come through (NULL creator is nil), only the active project's living cards are listed, and they
// come in backlog order.
func TestMySQLBacklogOrderReadsAclColumnsOfLivingActiveCards(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	ctx := context.Background()
	mustInit(t, r)
	ids := seedReorderCards(t, r, 5)
	other, err := r.CreateProject(ctx, fmt.Sprintf("backlog-order-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := r.DB.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE items SET deleted_at=NOW() WHERE id=?", ids[1])
	exec("UPDATE items SET archived_at=NOW() WHERE id=?", ids[2])
	exec("UPDATE items SET project_id=? WHERE id=?", other.ID, ids[3])
	exec("UPDATE items SET view_access=?, edit_access=?, created_by_user_id=NULL WHERE id=?", ViewAccessRestricted, EditAccessRestricted, ids[4])
	// Positions are given out of id order so the ordering is by backlog_position, not by id.
	exec("UPDATE items SET backlog_position=9 WHERE id=?", ids[0])
	exec("UPDATE items SET backlog_position=1 WHERE id=?", ids[4])

	got, err := r.BacklogOrder(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != ids[4] || got[1].ID != ids[0] {
		t.Fatalf("want living active cards [%d %d] in backlog order; got %+v", ids[4], ids[0], got)
	}
	if got[0].ViewAccess != ViewAccessRestricted || got[0].EditAccess != EditAccessRestricted || got[0].CreatedByUserID != nil {
		t.Fatalf("ACL columns not read: %+v", got[0])
	}
	if got[1].ViewAccess == "" || got[1].EditAccess == "" {
		t.Fatalf("open card must carry its access values: %+v", got[1])
	}
}
