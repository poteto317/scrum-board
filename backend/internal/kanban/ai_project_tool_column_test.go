package kanban

import (
	"strings"
	"testing"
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
	e := newProjectToolExecutor(fresh(), 1, nil, []Column{{ID: 1, Name: "Todo"}}, nil, false, nil)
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
