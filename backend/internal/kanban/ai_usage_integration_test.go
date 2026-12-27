package kanban

import (
	"reflect"
	"testing"
)

func TestMySQLAIUsage(t *testing.T) {
	ctx := t.Context()
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	check := func(want AIUsage) {
		t.Helper()
		got := must(r.GetAIUsage(ctx))(t)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("usage = %+v (limit %v), want %+v (limit %v)", got, derefOrNil(got.LimitTokens), want, derefOrNil(want.LimitTokens))
		}
	}

	mustExec(t, r.DB, "DELETE FROM ai_usage WHERE id=1")
	check(AIUsage{})
	if err := r.AddAIUsage(ctx, 1, 10, 20); err != nil {
		t.Fatal(err)
	}
	want := AIUsage{RequestCount: 1, InputTokens: 10, OutputTokens: 20}
	check(want)
	if err := r.SetAICreditLimit(ctx, int64Ptr(42)); err != nil {
		t.Fatal(err)
	}
	want.LimitTokens = int64Ptr(42)
	check(want)
	if err := r.AddAIUsage(ctx, 2, 5, 7); err != nil {
		t.Fatal(err)
	}
	want = AIUsage{RequestCount: 3, InputTokens: 15, OutputTokens: 27, LimitTokens: int64Ptr(42)}
	check(want)
	if err := r.SetAICreditLimit(ctx, int64Ptr(-1)); err == nil {
		t.Fatal("negative limit accepted")
	}
	check(want)
	if err := r.SetAICreditLimit(ctx, nil); err != nil {
		t.Fatal(err)
	}
	want.LimitTokens = nil
	check(want)
}
