package kanban

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A project's Done column keeps doneColumnLimit items. Older ones go to the archive (#413).

type doneLimitFixture struct {
	t                       *testing.T
	r                       MySQLRepository
	ctx                     context.Context
	todoID, doneID, closeID int64
	base                    time.Time
}

func newDoneLimitFixture(t *testing.T) doneLimitFixture {
	t.Helper()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	f := doneLimitFixture{t: t, r: r, ctx: context.Background(), base: time.Now().UTC().Add(-9 * 24 * time.Hour).Truncate(time.Second)}
	f.todoID, f.doneID, f.closeID = mysqlColumnID(t, r, "Todo"), mysqlColumnID(t, r, "Done"), mysqlColumnID(t, r, "Close")
	f.exec("DELETE FROM items") // the sample items
	return f
}

func (f doneLimitFixture) exec(query string, args ...any) int64 {
	f.t.Helper()
	res, err := f.r.DB.Exec(query, args...)
	if err != nil {
		f.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// fill puts n items into a column without going through the limit, the first one finished first.
func (f doneLimitFixture) fill(projectID, columnID int64, n int) []int64 {
	f.t.Helper()
	ids := make([]int64, n)
	for i := range ids {
		at := f.base.Add(time.Duration(i) * time.Minute)
		ids[i] = f.exec(`INSERT INTO items(column_id,project_id,title,description,position,done_at,updated_at) VALUES(?,?,?,'',?,?,?)`,
			columnID, projectID, fmt.Sprintf("filled %d", i), i, at, at)
		f.exec("INSERT INTO item_numbers(item_id,item_number,project_id) VALUES(?,?,?)", ids[i], 5000+ids[i], projectID)
	}
	return ids
}

func (f doneLimitFixture) secondProject() (projectID, doneID int64) {
	f.t.Helper()
	p := must(f.r.CreateProject(f.ctx, "second"))(f.t)
	return p.ID, must(f.r.GetColumnByName(f.ctx, p.ID, "Done"))(f.t).ID
}

func (f doneLimitFixture) ids(query string, args ...any) []int64 {
	f.t.Helper()
	return must(queryIDs(f.ctx, f.r.DB, query, args...))(f.t)
}

func (f doneLimitFixture) archived() []int64 {
	f.t.Helper()
	return f.ids("SELECT id FROM items WHERE archived_at IS NOT NULL ORDER BY id")
}

func (f doneLimitFixture) active(columnID int64) []int64 {
	f.t.Helper()
	return f.ids("SELECT id FROM items WHERE column_id=? AND archived_at IS NULL AND deleted_at IS NULL ORDER BY id", columnID)
}

func (f doneLimitFixture) wantArchived(want ...int64) {
	f.t.Helper()
	if got := f.archived(); !slices.Equal(got, want) {
		f.t.Fatalf("archived=%v, want %v", got, want)
	}
}

func (f doneLimitFixture) overflow(want int) {
	f.t.Helper()
	if got, err := f.r.ArchiveDoneOverflow(f.ctx); err != nil || got != want {
		f.t.Fatalf("ArchiveDoneOverflow() = %d, %v; want %d", got, err, want)
	}
}

func TestMySQLArchiveDoneOverflowKeepsTheLimit(t *testing.T) {
	f := newDoneLimitFixture(t)
	ids := f.fill(1, f.doneID, doneColumnLimit)
	f.overflow(0)
	f.wantArchived()
	extra := f.fill(1, f.doneID, 1)[0]
	f.exec("UPDATE items SET done_at=? WHERE id=?", f.base.Add(24*time.Hour), extra)
	f.overflow(1)
	f.wantArchived(ids[0])
}

func TestMySQLArchiveDoneOverflowTakesUnknownThenOldestThenLowestID(t *testing.T) {
	f := newDoneLimitFixture(t)
	ids := f.fill(1, f.doneID, doneColumnLimit+3)
	f.exec("UPDATE items SET done_at=NULL WHERE id=?", ids[20])
	f.exec("UPDATE items SET done_at=? WHERE id IN (?,?,?)", f.base.Add(-time.Hour), ids[5], ids[10], ids[15])
	f.overflow(3)
	f.wantArchived(ids[5], ids[10], ids[20])
}

func TestMySQLArchiveDoneOverflowGoesOnPastOneBatchInEveryProject(t *testing.T) {
	f := newDoneLimitFixture(t)
	secondID, secondDone := f.secondProject()
	first := f.fill(1, f.doneID, doneColumnLimit+archiveBatchSize+5)
	second := f.fill(secondID, secondDone, doneColumnLimit+1)
	f.fill(1, f.closeID, doneColumnLimit+1)
	f.overflow(archiveBatchSize + 6)
	f.wantArchived(append(slices.Clone(first[:archiveBatchSize+5]), second[0])...)
	if n := len(f.active(f.closeID)); n != doneColumnLimit+1 {
		t.Fatalf("Close kept %d items, want all %d", n, doneColumnLimit+1)
	}
	f.overflow(0)
}

func TestMySQLArchiveDoneOverflowDoesNotCountTrashedOrArchivedItems(t *testing.T) {
	f := newDoneLimitFixture(t)
	ids := f.fill(1, f.doneID, doneColumnLimit+2)
	f.exec("UPDATE items SET deleted_at=NOW(6) WHERE id=?", ids[30])
	f.exec("UPDATE items SET archived_at=NOW(6) WHERE id=?", ids[31])
	f.overflow(0)
	f.wantArchived(ids[31])
}

func TestMySQLArchiveDoneOverflowRecordsTheMoveAndKeepsTheEditTime(t *testing.T) {
	f := newDoneLimitFixture(t)
	if err := f.r.InitializeRoadmapNodes(f.ctx); err != nil {
		t.Fatal(err)
	}
	ids := f.fill(1, f.doneID, doneColumnLimit+2)
	node := must(f.r.CreateRoadmapNode(f.ctx, 1, RoadmapNodeInput{Title: "n"}))(t)
	if err := f.r.ReplaceRoadmapNodeItems(f.ctx, 1, node.ID, []int64{5000 + ids[1]}); err != nil {
		t.Fatal(err)
	}
	if verified := must(f.r.SetRoadmapNodeVerified(f.ctx, 1, node.ID))(t); verified.VerifiedAt == nil {
		t.Fatal("the node starts verified")
	}
	f.overflow(2)
	for i, id := range ids[:2] {
		item := must(f.r.GetItem(f.ctx, id))(t)
		at := f.base.Add(time.Duration(i) * time.Minute)
		if item.ArchivedAt == nil || !item.UpdatedAt.Equal(at) || item.DoneAt == nil || !item.DoneAt.Equal(at) {
			t.Fatalf("item %d: archived=%v updated=%v done=%v, want archived and %v kept", id, item.ArchivedAt, item.UpdatedAt, item.DoneAt, at)
		}
		page := must(f.r.History(f.ctx, 5000+id, 1, 0))(t)
		if len(page.Events) != 1 {
			t.Fatalf("history of %d = %+v", id, page.Events)
		}
		e := page.Events[0]
		if e.Kind != "updated" || len(e.Changes) != 1 || e.Changes[0].Field != "archivedAt" || e.Changes[0].Before != "" {
			t.Fatalf("history of %d = %+v", id, e)
		}
		recorded, err := time.Parse(time.RFC3339Nano, e.Changes[0].After)
		if err != nil || !recorded.Equal(*item.ArchivedAt) || !e.OccurredAt.Equal(*item.ArchivedAt) {
			t.Fatalf("history of %d says %v at %v, the item says %v (%v)", id, recorded, e.OccurredAt, item.ArchivedAt, err)
		}
	}
	var verified *time.Time
	if err := f.r.DB.QueryRow("SELECT verified_at FROM roadmap_nodes WHERE id=?", node.ID).Scan(&verified); err != nil || verified != nil {
		t.Fatalf("the node of an archived item stays verified: %v %v", verified, err)
	}
}

// doneEntries are the ways into Done. enter returns the item that entered. ancient ones bring a done_at
// older than anything in the column and keep it.
var doneEntries = []struct {
	name    string
	ancient bool
	enter   func(f doneLimitFixture) int64
}{
	{"create", false, func(f doneLimitFixture) int64 {
		return must(f.r.CreateItem(f.ctx, ItemInput{ColumnID: f.doneID, Title: "new"}))(f.t).ID
	}},
	{"recurring rule", false, func(f doneLimitFixture) int64 {
		rule := must(f.r.CreateRecurringRule(f.ctx, 1, RecurringRuleInput{Name: "r", Title: "fired", Cron: "0 9 * * *", Timezone: "UTC", ColumnID: f.doneID}))(f.t)
		f.exec("UPDATE recurring_rules SET created_at=? WHERE id=?", f.base, rule.ID)
		if created, _, failed, err := f.r.RunRecurring(f.ctx); err != nil || created != 1 || failed != 0 {
			f.t.Fatalf("RunRecurring: created=%d failed=%d err=%v", created, failed, err)
		}
		return f.ids("SELECT MAX(id) FROM items")[0]
	}},
	{"status change", false, func(f doneLimitFixture) int64 {
		id := f.fill(1, f.todoID, 1)[0]
		must(f.r.UpdateItem(f.ctx, id, ItemPatch{ColumnID: &f.doneID}))(f.t)
		return id
	}},
	{"unarchive", false, func(f doneLimitFixture) int64 {
		id := f.fill(1, f.doneID, 1)[0]
		f.exec("UPDATE items SET archived_at=NOW(6) WHERE id=?", id)
		must(f.r.RestoreArchivedItem(f.ctx, id, 1))(f.t)
		return id
	}},
	{"status change from Close", true, func(f doneLimitFixture) int64 {
		id := f.ancient(1, f.closeID)
		must(f.r.UpdateItem(f.ctx, id, ItemPatch{ColumnID: &f.doneID}))(f.t)
		return id
	}},
	{"drag from Close", true, func(f doneLimitFixture) int64 {
		id := f.ancient(1, f.closeID)
		shown := must(f.r.ReorderItems(f.ctx, []ItemColumnOrder{{ColumnID: f.closeID, ItemIDs: []int64{}}, {ColumnID: f.doneID, ItemIDs: append(f.active(f.doneID), id)}}))(f.t)
		want := f.active(f.doneID)
		got := []int64{}
		for _, item := range shown {
			got = append(got, item.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			f.t.Fatalf("the response of the drag shows %v, the board has %v", got, want)
		}
		return id
	}},
	{"project change from the other Done", true, func(f doneLimitFixture) int64 {
		otherID, otherDone := f.secondProject()
		f.fill(otherID, otherDone, doneColumnLimit+1)
		id := f.ancient(otherID, otherDone)
		projectID := int64(1)
		must(f.r.UpdateItem(f.ctx, id, ItemPatch{ProjectID: &projectID, ColumnID: &f.doneID}))(f.t)
		if n := len(f.active(otherDone)); n != doneColumnLimit+1 {
			f.t.Fatalf("the project the item left has %d items, want them untouched", n)
		}
		return id
	}},
	{"trash", true, func(f doneLimitFixture) int64 {
		id := f.ancient(1, f.doneID)
		f.exec("UPDATE items SET deleted_at=NOW(6) WHERE id=?", id)
		must(f.r.RestoreItem(f.ctx, id, 1))(f.t)
		return id
	}},
}

func (f doneLimitFixture) ancient(projectID, columnID int64) int64 {
	f.t.Helper()
	id := f.fill(projectID, columnID, 1)[0]
	f.exec("UPDATE items SET done_at=? WHERE id=?", f.base.Add(-time.Hour), id)
	return id
}

func TestMySQLEnteringAFullDoneColumnArchivesItsOldestItem(t *testing.T) {
	for _, tc := range doneEntries {
		t.Run(tc.name, func(t *testing.T) {
			f := newDoneLimitFixture(t)
			ids := f.fill(1, f.doneID, doneColumnLimit)
			entered := tc.enter(f)
			f.wantArchived(ids[0])
			active := f.active(f.doneID)
			if len(active) != doneColumnLimit || !slices.Contains(active, entered) {
				t.Fatalf("Done has %d items (entered %d in it: %v), want %d with it", len(active), entered, slices.Contains(active, entered), doneColumnLimit)
			}
			doneAt := must(f.r.GetItem(f.ctx, entered))(t).DoneAt
			if kept := doneAt != nil && doneAt.Before(f.base); kept != tc.ancient {
				t.Fatalf("done_at of the entered item = %v; the case expects an older one than the column: %v", doneAt, tc.ancient)
			}
		})
	}
}

func TestMySQLEnteringDoneWithRoomArchivesNothing(t *testing.T) {
	for _, tc := range doneEntries {
		t.Run(tc.name, func(t *testing.T) {
			f := newDoneLimitFixture(t)
			f.fill(1, f.doneID, doneColumnLimit-1)
			tc.enter(f)
			f.wantArchived()
			if n := len(f.active(f.doneID)); n != doneColumnLimit {
				t.Fatalf("Done has %d items, want %d", n, doneColumnLimit)
			}
		})
	}
}

func TestMySQLDraggingMoreThanTheLimitKeepsTheLimit(t *testing.T) {
	f := newDoneLimitFixture(t)
	ids := f.fill(1, f.closeID, doneColumnLimit+1)
	shown := must(f.r.ReorderItems(f.ctx, []ItemColumnOrder{{ColumnID: f.closeID, ItemIDs: []int64{}}, {ColumnID: f.doneID, ItemIDs: ids}}))(t)
	f.wantArchived(ids[0])
	if len(shown) != doneColumnLimit {
		t.Fatalf("the response shows %d items, want %d", len(shown), doneColumnLimit)
	}
}

// Done is over the limit here: with 30 items or less, a wrong call would archive nothing either.
func TestMySQLOnlyEnteringDoneAppliesTheLimit(t *testing.T) {
	for name, act := range map[string]func(f doneLimitFixture, ids []int64) error{
		"title edit": func(f doneLimitFixture, ids []int64) error {
			title := "edited"
			_, err := f.r.UpdateItem(f.ctx, ids[9], ItemPatch{Title: &title})
			return err
		},
		"status set to the same column": func(f doneLimitFixture, ids []int64) error {
			_, err := f.r.UpdateItem(f.ctx, ids[9], ItemPatch{ColumnID: &f.doneID})
			return err
		},
		"reorder inside Done": func(f doneLimitFixture, ids []int64) error {
			slices.Reverse(ids)
			_, err := f.r.ReorderItems(f.ctx, []ItemColumnOrder{{ColumnID: f.doneID, ItemIDs: ids}})
			return err
		},
		"drag to Close": func(f doneLimitFixture, ids []int64) error {
			_, err := f.r.ReorderItems(f.ctx, []ItemColumnOrder{{ColumnID: f.doneID, ItemIDs: ids[1:]}, {ColumnID: f.closeID, ItemIDs: ids[:1]}})
			return err
		},
		"status change to Close": func(f doneLimitFixture, ids []int64) error {
			_, err := f.r.UpdateItem(f.ctx, ids[9], ItemPatch{ColumnID: &f.closeID})
			return err
		},
		"create in Todo": func(f doneLimitFixture, _ []int64) error {
			_, err := f.r.CreateItem(f.ctx, ItemInput{ColumnID: f.todoID, Title: "todo"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newDoneLimitFixture(t)
			if err := act(f, f.fill(1, f.doneID, doneColumnLimit+3)); err != nil {
				t.Fatal(err)
			}
			f.wantArchived()
		})
	}
}

func TestMySQLCloseHasNoLimit(t *testing.T) {
	f := newDoneLimitFixture(t)
	f.fill(1, f.closeID, doneColumnLimit+3)
	must(f.r.CreateItem(f.ctx, ItemInput{ColumnID: f.closeID, Title: "closed"}))(t)
	if n := must(f.r.ArchiveDoneOverflow(f.ctx))(t); n != 0 {
		t.Fatalf("archived %d items of Close", n)
	}
	f.wantArchived()
}

func TestMySQLEnteringDoneDoesNotCountTrashedOrArchivedItems(t *testing.T) {
	for _, gone := range []string{"deleted_at", "archived_at"} {
		t.Run(gone, func(t *testing.T) {
			f := newDoneLimitFixture(t)
			ids := f.fill(1, f.doneID, doneColumnLimit)
			must(f.r.DB.Exec("UPDATE items SET "+gone+"=UTC_TIMESTAMP(6) WHERE id=?", ids[0]))(t)
			before := f.archived()
			must(f.r.CreateItem(f.ctx, ItemInput{ColumnID: f.doneID, Title: "new"}))(t)
			f.wantArchived(before...)
		})
	}
}

func TestMySQLOneEntryArchivesAtMostOneBatch(t *testing.T) {
	f := newDoneLimitFixture(t)
	ids := f.fill(1, f.doneID, doneColumnLimit+archiveBatchSize+20)
	must(f.r.CreateItem(f.ctx, ItemInput{ColumnID: f.doneID, Title: "new"}))(t)
	f.wantArchived(ids[:archiveBatchSize]...)
}

func TestMySQLConcurrentEntriesKeepTheLimit(t *testing.T) {
	f := newDoneLimitFixture(t)
	old := f.fill(1, f.doneID, doneColumnLimit)
	moving := f.fill(1, f.todoID, 8)
	sprint := must(f.r.CreateSprint(f.ctx, SprintCreateInput{ProjectID: 1, Name: "s", StartDate: "2026-12-01", EndDate: "2026-12-14"}))(t)
	members := append(slices.Clone(old[10:]), moving...)
	var wg sync.WaitGroup
	errs := make(chan error, 3*len(moving))
	for _, id := range moving {
		wg.Go(func() {
			_, err := f.r.UpdateItem(f.ctx, id, ItemPatch{ColumnID: &f.doneID})
			errs <- err
		})
		wg.Go(func() {
			_, err := f.r.ReplaceSprintItems(f.ctx, sprint.ID, members, nil)
			errs <- err
		})
		wg.Go(func() { errs <- f.r.ApplyCommandTemplatesToAllItems(f.ctx, nil) })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	f.wantArchived(old[:len(moving)]...)
}

func TestMySQLArchiveDoneItemsAddsUpBothRules(t *testing.T) {
	f := newDoneLimitFixture(t)
	due := f.fill(1, f.closeID, 2)
	f.exec("UPDATE items SET done_at=? WHERE column_id=?", time.Now().UTC().Add(-archiveAfterDone-time.Hour), f.closeID)
	ids := f.fill(1, f.doneID, doneColumnLimit+3)
	if n, err := f.r.ArchiveDoneItems(f.ctx); err != nil || n != 5 {
		t.Fatalf("ArchiveDoneItems() = %d, %v; want 5", n, err)
	}
	f.wantArchived(append(due, ids[:3]...)...)
}

func TestMySQLArchiveDoneItemsGoesOnAfterAFailure(t *testing.T) {
	f := newDoneLimitFixture(t)
	f.fill(1, f.closeID, 1)
	f.exec("UPDATE items SET done_at=? WHERE column_id=?", time.Now().UTC().Add(-archiveAfterDone-time.Hour), f.closeID)
	f.fill(1, f.doneID, doneColumnLimit+1)
	secondID, secondDone := f.secondProject()
	ids := f.fill(secondID, secondDone, doneColumnLimit+2)
	// Nothing of project 1 can be archived: neither its Close item that is due nor its Done column.
	f.exec("ALTER TABLE items ADD CONSTRAINT project_one_stays CHECK (archived_at IS NULL OR project_id<>1)")
	t.Cleanup(func() { f.exec("ALTER TABLE items DROP CHECK project_one_stays") })
	n, err := f.r.ArchiveDoneItems(f.ctx)
	if n != 2 || err == nil || strings.Count(err.Error(), "project_one_stays") != 2 {
		t.Fatalf("ArchiveDoneItems() = %d, %v; want 2 and both failures", n, err)
	}
	f.wantArchived(ids[:2]...)
}

func TestMySQLWeeklyReportSuggestsItemsTheLimitArchived(t *testing.T) {
	f := newDoneLimitFixture(t)
	ids := f.fill(1, f.doneID, doneColumnLimit+2)
	f.exec("UPDATE items SET assignee='mash'")
	f.exec("UPDATE items SET updated_at=done_at")
	f.overflow(2)
	f.exec("UPDATE items SET deleted_at=NOW(6), updated_at=updated_at WHERE id=?", ids[1])
	weekStart := f.base.AddDate(0, 0, -int(f.base.Weekday())).Truncate(24 * time.Hour)
	got := must(f.r.ListWeeklyReportSuggestions(f.ctx, User{ID: 99, LoginName: "mash", Role: RoleAdmin}, weekStart))(t)
	titles := []string{}
	for _, s := range got {
		titles = append(titles, s.Title)
	}
	if !slices.Contains(titles, "filled 0") || slices.Contains(titles, "filled 1") {
		t.Fatalf("suggestions=%v, want the archived item and not the trashed one", titles)
	}
}

type failingOverflow struct{ called *bool }

func (f failingOverflow) ArchiveDoneOverflow(context.Context) (int, error) {
	*f.called = true
	return 3, errors.New("db is away")
}

func TestArchiveDoneOverflowBestEffortLogsAFailure(t *testing.T) {
	logs := captureLogs(t)
	called := false
	ArchiveDoneOverflowBestEffort(context.Background(), failingOverflow{&called})
	if !called || !strings.Contains(logs.String(), "db is away") {
		t.Fatalf("called=%v logs=%q", called, logs.String())
	}
}
