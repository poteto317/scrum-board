package kanban

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func testRecurringExecutor(t *testing.T) (*memoryRepo, *projectToolExecutor) {
	t.Helper()
	repo := fresh()
	if repo.recurringRules == nil {
		repo.recurringRules = map[int64]RecurringRule{}
	}
	repo.recurringRules[1] = RecurringRule{ID: 1, ProjectID: 1, Name: "週次", Title: "点検", Cron: "0 9 * * 6", Timezone: "Asia/Tokyo", ColumnID: 1, Enabled: true}
	repo.recurringRules[2] = RecurringRule{ID: 2, ProjectID: 2, Name: "他PJ", Title: "x", Cron: "0 9 * * 1", Timezone: "Asia/Tokyo", ColumnID: 1, Enabled: true}
	e := newProjectToolExecutor(repo, 1, &repo.users[0], repo.sortedColumns(), repo.sortedColumns(), repo.labels, false, nil)
	return repo, e
}

func TestListRecurringRulesURLProjectOnly(t *testing.T) {
	_, e := testRecurringExecutor(t)
	got := runTool(t, e, toolListRecurringRules, `{}`)
	if !strings.Contains(got, `"name":"週次"`) || strings.Contains(got, "他PJ") {
		t.Fatalf("list=%s", got)
	}
	if !e.recurringRulesListed {
		t.Fatal("list must mark rules as listed")
	}
	// cross-project search does not widen recurring list
	_, e = testRecurringExecutor(t)
	e.crossProject = true
	got = runTool(t, e, toolListRecurringRules, `{}`)
	if strings.Contains(got, "他PJ") {
		t.Fatalf("cross-project must not list other project's rules: %s", got)
	}
}

func TestRecurringProposalsRequireList(t *testing.T) {
	_, e := testRecurringExecutor(t)
	if got := runTool(t, e, toolProposeRecurringSetEn, `{"id":1,"enabled":false}`); !strings.Contains(got, toolErrRecurringNotListed) {
		t.Fatalf("set_enabled: %s", got)
	}
	if got := runTool(t, e, toolProposeRecurringDelete, `{"id":1}`); !strings.Contains(got, toolErrRecurringNotListed) {
		t.Fatalf("delete: %s", got)
	}
}

func TestRecurringProposalsAfterList(t *testing.T) {
	_, e := testRecurringExecutor(t)
	_ = runTool(t, e, toolListRecurringRules, `{}`)
	if got := runTool(t, e, toolProposeRecurringSetEn, `{"id":1,"enabled":true}`); !strings.Contains(got, toolErrRecurringSameEnabled) {
		t.Fatalf("same enabled: %s", got)
	}
	decodeProposed(t, runTool(t, e, toolProposeRecurringSetEn, `{"id":1,"enabled":false}`))
	if got := runTool(t, e, toolProposeRecurringDelete, `{"id":99}`); !strings.Contains(got, toolErrRecurringNotFound) {
		t.Fatalf("missing id: %s", got)
	}
	decodeProposed(t, runTool(t, e, toolProposeRecurringDelete, `{"id":1}`))
	p := e.Proposals()
	if len(p) != 2 || p[0].Kind != ProposalKindRecurringSetEnabled || *p[0].BaseEnabled != true || *p[0].TargetEnabled != false {
		t.Fatalf("set_enabled draft=%+v", p[0])
	}
	if p[1].Kind != ProposalKindRecurringDelete || *p[1].RecurringRuleID != 1 {
		t.Fatalf("delete draft=%+v", p[1])
	}
}

func TestRecurringCreateProposal(t *testing.T) {
	_, e := testRecurringExecutor(t)
	if got := runTool(t, e, toolProposeRecurringCreate, `{"name":"","title":"t","cron":"0 9 * * 6"}`); !strings.Contains(got, toolErrRecurringInvalid) {
		t.Fatalf("bad name: %s", got)
	}
	decodeProposed(t, runTool(t, e, toolProposeRecurringCreate, `{"name":"毎週土曜","title":"点検","cron":"0 9 * * 6"}`))
	p := e.Proposals()[0]
	if p.Kind != ProposalKindRecurringCreate || *p.RecurringName != "毎週土曜" || *p.Timezone != "Asia/Tokyo" || *p.ColumnName != "Todo" {
		t.Fatalf("create draft=%+v", p)
	}
}

func TestRecurringProposalLimitMixed(t *testing.T) {
	_, e := testRecurringExecutor(t)
	_ = runTool(t, e, toolListRecurringRules, `{}`)
	if got := runTool(t, e, toolProposeRecurringSetEn, `{"id":1,"enabled":true}`); !strings.Contains(got, toolErrRecurringSameEnabled) {
		t.Fatalf("reject: %s", got)
	}
	for i := range 4 {
		decodeProposed(t, runTool(t, e, toolProposeItemCreate, fmt.Sprintf(`{"title":"作る%d"}`, i)))
	}
	decodeProposed(t, runTool(t, e, toolProposeRecurringCreate, `{"name":"n","title":"t","cron":"0 9 * * 1"}`))
	if got := runTool(t, e, toolProposeRecurringDelete, `{"id":1}`); !strings.Contains(got, toolErrProposalLimit) || len(e.Proposals()) != maxProposalsPerQuestion {
		t.Fatalf("limit: %s proposals=%d", got, len(e.Proposals()))
	}
}

func TestRecurringListResultShape(t *testing.T) {
	_, e := testRecurringExecutor(t)
	var body map[string]any
	if err := json.Unmarshal([]byte(runTool(t, e, toolListRecurringRules, `{}`)), &body); err != nil {
		t.Fatal(err)
	}
	rules := body["rules"].([]any)
	row := rules[0].(map[string]any)
	for _, key := range []string{"id", "name", "title", "cron", "timezone", "enabled", "columnId"} {
		if row[key] == nil {
			t.Fatalf("missing %s in %v", key, row)
		}
	}
}