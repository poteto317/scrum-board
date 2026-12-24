package kanban

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseProposeColumnInput(t *testing.T) {
	name, ok, nameOK := parseProposeColumnInput([]byte(`{"name":"  保留 "}`))
	if !ok || !nameOK || name != "保留" {
		t.Fatalf("name=%q ok=%v nameOK=%v", name, ok, nameOK)
	}
	for _, input := range []string{`{}`, `{"name":1}`, `{"name":"x","projectId":2}`} {
		if _, ok, _ := parseProposeColumnInput([]byte(input)); ok {
			t.Errorf("%s: accepted", input)
		}
	}
	for _, input := range []string{
		`{"name":"   "}`,
		`{"name":"` + strings.Repeat("あ", 61) + `"}`,
		`{"name":"\u200b"}`,
		`{"name":"保\u202e留"}`,
		`{"name":"\u3164"}`,
		`{"name":"\u2800"}`,
		`{"name":"\ufe0f"}`,
		`{"name":"保留\u034f"}`,
		`{"name":"保\n留"}`,
		`{"name":"保\u2028留"}`,
		`{"name":"保\u2029留"}`,
	} {
		if _, ok, nameOK := parseProposeColumnInput([]byte(input)); !ok || nameOK {
			t.Errorf("%q: ok=%v nameOK=%v", input, ok, nameOK)
		}
	}
}

func TestColumnCreateDraft(t *testing.T) {
	columns := []Column{{ID: 1, Name: "Todo"}, {ID: 2, Name: "Review"}}
	pending := []ProjectAIProposalDraft{
		{Kind: ProposalKindColumnCreate, ColumnName: ptrTo("Blocked")},
		{Kind: ProposalKindItemCreate, ColumnName: ptrTo("保留")},
	}
	for name, want := range map[string]string{
		"Done": toolErrColumnReserved, "done": toolErrColumnReserved, "CLOSE": toolErrColumnReserved,
		"Close\ufe0f": toolErrColumnReserved, "Done\U000E0100": toolErrColumnReserved,
		"Review\ufe0f": toolErrColumnExists, "Blocked\ufe0f": toolErrColumnExists,
		"todo": toolErrColumnExists, "Review": toolErrColumnExists, "blocked": toolErrColumnExists,
	} {
		if _, problem := columnCreateDraft(columns, pending, name); problem != want {
			t.Errorf("%s: problem=%q want %q", name, problem, want)
		}
	}
	// An emoji with a variation selector is a proper name and is kept as written.
	if d, problem := columnCreateDraft(columns, nil, "⚠\ufe0f 注意"); problem != "" || *d.ColumnName != "⚠\ufe0f 注意" {
		t.Fatalf("emoji: draft=%+v problem=%q", d, problem)
	}
	// Only a pending column proposal takes its name; an item proposal's column does not.
	draft, problem := columnCreateDraft(columns, pending, "保留")
	if problem != "" || draft.Kind != ProposalKindColumnCreate || draft.ColumnName == nil || *draft.ColumnName != "保留" || draft.ColumnID != nil {
		t.Fatalf("draft=%+v problem=%q", draft, problem)
	}
}

func TestProposeColumnCreateTool(t *testing.T) {
	e := newProjectToolExecutor(fresh(), 1, nil, []Column{{ID: 1, Name: "Todo"}}, []Column{{ID: 1, Name: "Todo"}}, nil, false, nil)
	decodeProposed(t, runTool(t, e, toolProposeColumnCreate, `{"name":" 保留 "}`))
	got := e.Proposals()
	if len(got) != 1 || got[0].Kind != ProposalKindColumnCreate || *got[0].ColumnName != "保留" {
		t.Fatalf("proposals=%+v", got)
	}
	for input, want := range map[string]string{
		`{"name":"保留"}`: toolErrColumnExists, `{"name":" Done "}`: toolErrColumnReserved,
		`{"name":" Todo "}`: toolErrColumnExists, `{"name":""}`: toolErrColumnName, `{}`: toolErrInvalidInput,
	} {
		if out := runTool(t, e, toolProposeColumnCreate, input); !strings.Contains(out, want) {
			t.Errorf("%s: %s", input, out)
		}
	}
	if len(e.Proposals()) != 1 {
		t.Fatalf("rejected ones must not be collected: %+v", e.Proposals())
	}
}

// A column proposal is stored with the name only: there is no column yet.
func TestColumnCreateProposalIsStoredWithoutAColumn(t *testing.T) {
	repo := fresh()
	conversation := proposalTurn(t, repo, 1, 1, ProjectAIProposalDraft{Kind: ProposalKindColumnCreate, ColumnName: ptrTo("保留")})
	got := assistantProposals(t, repo, 1, 1, conversation)
	if len(got) != 1 || got[0].Kind != ProposalKindColumnCreate || got[0].ColumnName == nil || *got[0].ColumnName != "保留" || got[0].ColumnID != nil {
		t.Fatalf("proposals=%+v", got)
	}
}

// Each project has its own Doing: the search looks at all of them, and the names are listed once.
func TestSearchStatusCoversEveryProject(t *testing.T) {
	columns := []Column{{ProjectID: 1, ID: 1, Name: "Todo"}, {ProjectID: 1, ID: 2, Name: "Doing"}, {ProjectID: 2, ID: 7, Name: "doing"}}
	if ids, unknown := resolveSearchStatus(" DOING ", columns); unknown || !slices.Equal(ids, []int64{2, 7}) {
		t.Errorf("ids = %v, unknown = %v", ids, unknown)
	}
	if ids, unknown := resolveSearchStatus("Review", columns); !unknown || len(ids) != 0 {
		t.Errorf("an unknown name = %v, %v", ids, unknown)
	}
	if got := uniqueColumnNames(columns); !slices.Equal(got, []string{"Todo", "Doing"}) {
		t.Errorf("names = %q", got)
	}
}

// The prompt tells the names a proposal can use from those only the search knows.
func TestPromptTellsColumnsOfOtherProjectsApart(t *testing.T) {
	own := projectColumns{{ProjectID: 2, ID: 7, Name: "Todo"}}
	const heading = "ほかのプロジェクトだけにある列"
	got := buildProjectChatSystem("p", time.Now(), own, []Column{{ProjectID: 1, ID: 1, Name: "todo"}, {ProjectID: 1, ID: 2, Name: "QA"}, own[0]}, nil, nil, true)
	before, after, ok := strings.Cut(got, heading)
	if !ok || strings.Contains(before, "QA") || !strings.Contains(before, "Todo") || !strings.Contains(after, "QA") || strings.Contains(after, "todo") {
		t.Errorf("columns in the prompt:\n%s", got[strings.Index(got, "列（status"):])
	}
	if got := buildProjectChatSystem("p", time.Now(), own, own, nil, nil, false); strings.Contains(got, heading) {
		t.Error("the heading shows without another project")
	}
}

// What the search covers must not widen what a proposal may use.
func TestProposalsUseTheColumnsOfTheConversation(t *testing.T) {
	own := projectColumns{{ProjectID: 2, ID: 7, Name: "Todo"}}
	all := []Column{{ProjectID: 1, ID: 1, Name: "Todo"}, {ProjectID: 1, ID: 2, Name: "Secret"}, own[0]}
	e := newProjectToolExecutor(fresh(), 2, nil, own, all, nil, true, nil)
	if d, problem := itemCreateDraft(e.columns, "t", "d"); problem != "" || *d.ColumnID != 7 {
		t.Errorf("new item = %+v, %q, want column 7", d, problem)
	}
	if _, problem := statusChangeDraft(Item{ColumnID: 7}, e.columns, "Secret"); problem != toolErrUnknownStatus {
		t.Errorf("a status of another project = %q", problem)
	}
	if _, problem := columnCreateDraft(e.columns, nil, "Secret"); problem != "" {
		t.Errorf("a name only another project has = %q, want it to be free", problem)
	}
}
