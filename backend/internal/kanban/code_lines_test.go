package kanban

import (
	"strings"
	"testing"
)

func TestPrepareCodeLineRecordInput(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	valid := func() CodeLineRecordInput {
		return CodeLineRecordInput{ProductLines: n(10), TestLines: n(5), Branch: " main "}
	}
	out, problem := prepareCodeLineRecordInput(valid())
	if problem != "" || out != (PreparedCodeLineInput{ProductLines: 10, TestLines: 5, Branch: "main"}) {
		t.Fatalf("valid: %+v %q", out, problem)
	}
	for name, tc := range map[string]struct {
		edit func(*CodeLineRecordInput)
		ok   bool
	}{
		"zero":            {func(in *CodeLineRecordInput) { in.ProductLines, in.TestLines = n(0), n(0) }, true},
		"max":             {func(in *CodeLineRecordInput) { in.ProductLines = n(maxCodeLines) }, true},
		"no product":      {func(in *CodeLineRecordInput) { in.ProductLines = nil }, false},
		"no test":         {func(in *CodeLineRecordInput) { in.TestLines = nil }, false},
		"negative":        {func(in *CodeLineRecordInput) { in.ProductLines = n(-1) }, false},
		"negative test":   {func(in *CodeLineRecordInput) { in.TestLines = n(-1) }, false},
		"over max":        {func(in *CodeLineRecordInput) { in.TestLines = n(maxCodeLines + 1) }, false},
		"blank branch":    {func(in *CodeLineRecordInput) { in.Branch = "  " }, false},
		"long branch":     {func(in *CodeLineRecordInput) { in.Branch = strings.Repeat("b", 201) }, false},
		"long commit":     {func(in *CodeLineRecordInput) { in.CommitSha = strings.Repeat("a", 65) }, false},
		"long note":       {func(in *CodeLineRecordInput) { in.Note = strings.Repeat("あ", 501) }, false},
		"note at maximum": {func(in *CodeLineRecordInput) { in.Note = strings.Repeat("あ", 500) }, true},
	} {
		in := valid()
		tc.edit(&in)
		if _, problem := prepareCodeLineRecordInput(in); (problem == "") != tc.ok {
			t.Errorf("%s: problem = %q, want ok=%v", name, problem, tc.ok)
		}
	}
}
