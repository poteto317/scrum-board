package kanban

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// livingCall is one ListLivingItemsAfter call seen by scriptedLivingRepo.
type livingCall struct {
	afterID  int64
	limit    int
	returned int
}

// scriptedLivingRepo wraps memoryRepo and records every page read of the repair API.
type scriptedLivingRepo struct {
	*memoryRepo
	calls      []livingCall
	failOnCall int  // 1-based call that fails; 0 = never
	maxCalls   int  // calls past this (50 if 0) return an error, so a cursor that never advances ends the test instead of hanging it
	stuckPage  bool // answer every call with the first page again (a cursor that does not advance)
	reversed   bool // answer every page in descending id order
	ignoreSize bool // read everything in one page whatever limit is asked for
	first      []Item
}

func (c *scriptedLivingRepo) ListLivingItemsAfter(ctx context.Context, afterID int64, limit int) ([]Item, error) {
	call := livingCall{afterID: afterID, limit: limit}
	c.calls = append(c.calls, call)
	n := len(c.calls)
	if n > cmp.Or(c.maxCalls, 50) {
		return nil, errors.New("too many page reads")
	}
	if c.failOnCall == n {
		return nil, errors.New("page boom")
	}
	if c.stuckPage && c.first != nil {
		c.calls[n-1].returned = len(c.first)
		return slices.Clone(c.first), nil
	}
	if c.ignoreSize {
		limit = 1 << 30
	}
	items, err := c.memoryRepo.ListLivingItemsAfter(ctx, afterID, limit)
	if err != nil {
		return nil, err
	}
	if c.reversed {
		slices.Reverse(items)
	}
	if c.first == nil {
		c.first = slices.Clone(items)
	}
	c.calls[n-1].returned = len(items)
	return items, nil
}

// seededID is the id of the k-th live item of seedDoubledItems (ids are 3, 6, 9, ..., never consecutive).
func seededID(k int) int64 { return int64(3 * k) }

// seedDoubledItems adds `living` live items with ids 3, 6, 9, ... (never consecutive). Every doubledEvery-th item
// has a description that folds ("あいうあいう"), and so do the 200th, 201st, 400th and 401st: the items on both
// sides of the page boundaries. Beside each of those four there is a deleted item and an archived item whose
// description also folds; they must be neither read nor changed.
func seedDoubledItems(repo *memoryRepo, living, doubledEvery int) {
	now := time.Now().UTC()
	boundary := map[int]bool{200: true, 201: true, 400: true, 401: true}
	for k := 1; k <= living; k++ {
		id := seededID(k)
		desc := "plain"
		if (doubledEvery > 0 && k%doubledEvery == 0) || boundary[k] {
			desc = "あいうあいう"
		}
		repo.cards[id] = Item{ID: id, Number: id, ColumnID: 1, ProjectID: 1, Title: "live", Description: desc}
		if boundary[k] {
			repo.cards[id+1] = Item{ID: id + 1, Number: id + 1, ColumnID: 1, ProjectID: 1, Title: "deleted", Description: "あいうあいう", DeletedAt: &now}
			repo.cards[id+2] = Item{ID: id + 2, Number: id + 2, ColumnID: 1, ProjectID: 1, Title: "archived", Description: "あいうあいう", ArchivedAt: &now}
		}
	}
}

func postRepair(t *testing.T, repo Repository, body string) (int, doubledRepairResponse, string) {
	t.Helper()
	w := request(NewHandler(repo), "POST", "/api/admin/repair-doubled-text", body)
	var resp doubledRepairResponse
	if w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
	}
	return w.Code, resp, w.Body.String()
}

func TestRepairDoubledTextReadsInBoundedPages(t *testing.T) {
	for _, tc := range []struct {
		living    int
		wantCalls int
	}{{0, 1}, {1, 1}, {199, 1}, {200, 2}, {450, 3}, {400, 3}} {
		repo := &scriptedLivingRepo{memoryRepo: fresh()}
		seedDoubledItems(repo.memoryRepo, tc.living, 50)
		code, resp, body := postRepair(t, repo, `{"dryRun":true}`)
		if code != 200 {
			t.Fatalf("living %d: %d %s", tc.living, code, body)
		}
		if resp.Scanned != tc.living {
			t.Fatalf("living %d: scanned %d", tc.living, resp.Scanned)
		}
		if len(repo.calls) != tc.wantCalls {
			t.Fatalf("living %d: %d page reads, want %d: %+v", tc.living, len(repo.calls), tc.wantCalls, repo.calls)
		}
		var lastID int64
		for i, c := range repo.calls {
			if c.limit != doubledTextPageSize || c.returned > c.limit {
				t.Fatalf("living %d: call %d is unbounded: %+v", tc.living, i+1, c)
			}
			if c.afterID != lastID {
				t.Fatalf("living %d: call %d starts after %d, want %d", tc.living, i+1, c.afterID, lastID)
			}
			if c.returned > 0 {
				lastID = seededID(i*doubledTextPageSize + c.returned)
			}
		}
	}
}

// The expected result is counted by hand: items 50, 100, ... 450 fold, and so do the 201st and the 401st.
func TestRepairDoubledTextPagedResultMatchesWholeRead(t *testing.T) {
	var wantIDs []int64
	for _, k := range []int{50, 100, 150, 200, 201, 250, 300, 350, 400, 401, 450} {
		wantIDs = append(wantIDs, seededID(k))
	}
	// Items of the second and third page also carry a solution to fold and one that hits the fold limit, so the
	// comparison covers the solution repairs and the warnings across pages.
	deep := "a"
	for range doubledTextFoldLimit + 1 {
		deep += deep
	}
	run := func(ignoreSize bool) (doubledRepairResponse, *memoryRepo) {
		repo := &scriptedLivingRepo{memoryRepo: fresh(), ignoreSize: ignoreSize}
		seedDoubledItems(repo.memoryRepo, 450, 50)
		for k, solution := range map[int]string{250: "xyxy", 410: deep} {
			it := repo.cards[seededID(k)]
			it.Solution = solution
			repo.cards[it.ID] = it
		}
		code, resp, body := postRepair(t, repo, `{"dryRun":false}`)
		if code != 200 {
			t.Fatalf("%d %s", code, body)
		}
		return resp, repo.memoryRepo
	}
	paged, repo := run(false)
	whole, _ := run(true)
	if !reflect.DeepEqual(paged, whole) {
		t.Fatalf("paged and whole reads differ:\npaged %+v\nwhole %+v", paged, whole)
	}
	// 250 already folds its description; 410 is a new id, repaired through its solution only.
	wantIDs = append(wantIDs, seededID(410))
	slices.Sort(wantIDs)
	wantWarnings := []string{foldLimitWarning(seededID(410), "solution")}
	if !slices.Equal(paged.Warnings, wantWarnings) || paged.SolutionRepaired != 2 {
		t.Fatalf("solutions and warnings: %+v", paged)
	}
	if paged.Scanned != 450 || paged.DescriptionRepaired != len(wantIDs)-1 || !slices.Equal(paged.ItemIDs, wantIDs) {
		t.Fatalf("result: %+v", paged)
	}
	for _, id := range wantIDs {
		if id == seededID(410) {
			continue
		}
		if got := repo.cards[id].Description; got != "あいう" {
			t.Fatalf("item %d not folded: %q", id, got)
		}
	}
	for _, k := range []int{200, 201, 400, 401} {
		for _, id := range []int64{seededID(k) + 1, seededID(k) + 2} {
			if repo.cards[id].Description != "あいうあいう" {
				t.Fatalf("deleted/archived item %d changed", id)
			}
		}
	}
}

func TestRepairDoubledTextFailsOnALaterPage(t *testing.T) {
	logs := captureLogs(t)
	repo := &scriptedLivingRepo{memoryRepo: fresh(), failOnCall: 2}
	seedDoubledItems(repo.memoryRepo, 450, 50)
	repo.updateItemFail = errors.New("update boom")
	repo.updateItemFailID = seededID(100) // on the first page
	code, _, body := postRepair(t, repo, `{"dryRun":false}`)
	if code != 500 {
		t.Fatalf("code %d %s", code, body)
	}
	if strings.Contains(body, "repairs") || strings.Contains(body, "failedItemIds") {
		t.Fatalf("a partial result must not be in the response: %s", body)
	}
	if got := repo.cards[seededID(50)].Description; got != "あいう" {
		t.Fatalf("the first page's repair must stay: %q", got)
	}
	if got := repo.cards[seededID(250)].Description; got != "あいうあいう" {
		t.Fatalf("a later page must be untouched: %q", got)
	}
	out := logs.String()
	for _, want := range []string{"repair-doubled-text: stopped after a failed page read", "applied=3", "failed=1", "afterId=" + strconv.FormatInt(seededID(doubledTextPageSize), 10), "appliedIds", "failedIds"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log lacks %q: %s", want, out)
		}
	}
}

func TestRepairDoubledTextLogCapsTheIds(t *testing.T) {
	logs := captureLogs(t)
	repo := &scriptedLivingRepo{memoryRepo: fresh(), failOnCall: 2}
	seedDoubledItems(repo.memoryRepo, 450, 1)
	if code, _, body := postRepair(t, repo, `{"dryRun":false}`); code != 500 {
		t.Fatalf("code %d %s", code, body)
	}
	out := logs.String()
	if !strings.Contains(out, "applied=200") {
		t.Fatalf("the count must be the real one: %s", out)
	}
	m := regexp.MustCompile(`appliedIds="?\[([^\]]*)\]`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no appliedIds in the log: %s", out)
	}
	ids := strings.Fields(m[1])
	if len(ids) != 50 || ids[0] != "3" {
		t.Fatalf("appliedIds must be the first 50: %d %v", len(ids), ids[:min(3, len(ids))])
	}
}

func TestRepairDoubledTextStopsWhenTheCursorDoesNotAdvance(t *testing.T) {
	logs := captureLogs(t)
	repo := &scriptedLivingRepo{memoryRepo: fresh(), stuckPage: true, maxCalls: 20}
	seedDoubledItems(repo.memoryRepo, 450, 50)
	code, _, body := postRepair(t, repo, `{"dryRun":false}`)
	if code != 500 {
		t.Fatalf("code %d %s", code, body)
	}
	if len(repo.calls) >= repo.maxCalls {
		t.Fatalf("the handler kept reading: %d calls", len(repo.calls))
	}
	if !strings.Contains(logs.String(), "repair-doubled-text: stopped after a failed page read") {
		t.Fatalf("no log: %s", logs.String())
	}
}

func TestRepairDoubledTextStopsOnAnUnorderedPage(t *testing.T) {
	repo := &scriptedLivingRepo{memoryRepo: fresh(), reversed: true, maxCalls: 20}
	seedDoubledItems(repo.memoryRepo, 450, 50)
	if code, _, body := postRepair(t, repo, `{"dryRun":false}`); code != 500 {
		t.Fatalf("code %d %s", code, body)
	}
	if len(repo.calls) != 1 {
		t.Fatalf("the unordered page must stop the run at once, not by the call cap: %d calls", len(repo.calls))
	}
	for id, c := range repo.cards {
		if c.Description != "plain" && c.Description != "あいうあいう" {
			t.Fatalf("a page that breaks the contract must not be written: item %d is %q", id, c.Description)
		}
	}
}

// A dry run writes nothing, so a run that stops has nothing to record.
func TestRepairDoubledTextDryRunStoppedLogsNothing(t *testing.T) {
	logs := captureLogs(t)
	repo := &scriptedLivingRepo{memoryRepo: fresh(), failOnCall: 2}
	seedDoubledItems(repo.memoryRepo, 450, 50)
	if code, _, body := postRepair(t, repo, `{"dryRun":true}`); code != 500 {
		t.Fatalf("code %d %s", code, body)
	}
	if got := repo.cards[seededID(50)].Description; got != "あいうあいう" {
		t.Fatalf("a dry run changed an item: %q", got)
	}
	if strings.Contains(logs.String(), "stopped after a failed page read") {
		t.Fatalf("a dry run wrote nothing, so there is nothing to log: %s", logs.String())
	}
}

func TestValidateLivingPage(t *testing.T) {
	page := func(ids ...int64) []Item {
		out := []Item{}
		for _, id := range ids {
			out = append(out, Item{ID: id})
		}
		return out
	}
	for _, tc := range []struct {
		name    string
		items   []Item
		afterID int64
		ok      bool
	}{
		{"empty", page(), 5, true},
		{"ascending", page(6, 9, 12), 5, true},
		{"first equals afterID", page(5, 6), 5, false},
		{"first below afterID", page(4, 6), 5, false},
		{"duplicate", page(6, 6), 5, false},
		{"descending", page(9, 6), 5, false},
	} {
		if err := validateLivingPage(tc.items, tc.afterID); (err == nil) != tc.ok {
			t.Fatalf("%s: err %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

func TestPlanDoubledRepair(t *testing.T) {
	plan := planDoubledRepair(Item{ID: 7, Description: "あいうあいう", Solution: "plain"})
	if !plan.descChanged || plan.solChanged || plan.patch.Description == nil || *plan.patch.Description != "あいう" || plan.patch.Solution != nil || len(plan.warnings) != 0 {
		t.Fatalf("description only: %+v", plan)
	}
	plan = planDoubledRepair(Item{ID: 8, Description: "plain", Solution: "xyxy"})
	if plan.descChanged || !plan.solChanged || plan.patch.Description != nil || *plan.patch.Solution != "xy" {
		t.Fatalf("solution only: %+v", plan)
	}
	plan = planDoubledRepair(Item{ID: 9, Description: "plain", Solution: "plain"})
	if plan.descChanged || plan.solChanged || len(plan.warnings) != 0 {
		t.Fatalf("nothing: %+v", plan)
	}
	deep := strings.Repeat("a", 1)
	for range doubledTextFoldLimit + 1 {
		deep += deep
	}
	plan = planDoubledRepair(Item{ID: 10, Description: deep})
	if len(plan.warnings) != 1 || plan.warnings[0] != foldLimitWarning(10, "description") {
		t.Fatalf("fold limit: %+v", plan.warnings)
	}
}

func TestLogStoppedRepairRecordsOnlyWhatHappened(t *testing.T) {
	many := func(n int) []int64 {
		out := []int64{}
		for i := 1; i <= n; i++ {
			out = append(out, int64(i))
		}
		return out
	}
	for _, tc := range []struct {
		name            string
		applied, failed []int64
		want            []string
	}{
		{"nothing", nil, nil, nil},
		{"only writes", many(2), nil, []string{"applied=2", "failed=0"}},
		{"only failures", nil, many(3), []string{"applied=0", "failed=3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := captureLogs(t)
			logStoppedRepair(tc.applied, tc.failed, 9, errors.New("boom"))
			if tc.want == nil {
				if logs.String() != "" {
					t.Fatalf("nothing happened, so nothing to log: %s", logs.String())
				}
				return
			}
			for _, want := range tc.want {
				if !strings.Contains(logs.String(), want) {
					t.Fatalf("log lacks %q: %s", want, logs.String())
				}
			}
		})
	}
	t.Run("the failed ids are capped too", func(t *testing.T) {
		logs := captureLogs(t)
		logStoppedRepair(nil, many(doubledLogIDLimit+10), 9, errors.New("boom"))
		m := regexp.MustCompile(`failedIds="?\[([^\]]*)\]`).FindStringSubmatch(logs.String())
		if m == nil || len(strings.Fields(m[1])) != doubledLogIDLimit || !strings.Contains(logs.String(), "failed=60") {
			t.Fatalf("failedIds must be the first %d of 60: %s", doubledLogIDLimit, logs.String())
		}
	})
}
