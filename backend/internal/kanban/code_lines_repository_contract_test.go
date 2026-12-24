package kanban

// The same checks run against memoryRepo and MySQLRepository, so the test fake cannot drift from
// the store that production uses.

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type codeLineContractStore interface {
	CodeLineRepository
	CreateProject(context.Context, string) (Project, error)
	UpdateUser(context.Context, int64, UserPatch, int64) (User, error)
}

func runCodeLineRepositoryContract(t *testing.T, store codeLineContractStore) {
	t.Helper()
	ctx := context.Background()
	project := func(name string) int64 {
		p, err := store.CreateProject(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	displayName := "Contract Tester"
	user, err := store.UpdateUser(ctx, 1, UserPatch{DisplayName: &displayName}, 1)
	if err != nil {
		t.Fatal(err)
	}
	own, other, limit := project("lines-contract"), project("lines-other"), project("lines-limit")
	create := func(projectID int64, in PreparedCodeLineInput) CodeLineRecord {
		t.Helper()
		rec, err := store.CreateCodeLineRecord(ctx, projectID, user.ID, in)
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	list := func(projectID int64) []CodeLineRecord {
		t.Helper()
		got, err := store.ListCodeLineRecords(ctx, projectID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	same := func(got, want CodeLineRecord) {
		t.Helper()
		if !got.CreatedAt.Equal(want.CreatedAt) {
			t.Errorf("createdAt = %v, want %v", got.CreatedAt, want.CreatedAt)
		}
		got.CreatedAt = want.CreatedAt
		if got != want {
			t.Errorf("record = %+v, want %+v", got, want)
		}
	}

	if got := list(own); got == nil || len(got) != 0 {
		t.Errorf("empty project: %#v", got)
	}
	older := create(own, PreparedCodeLineInput{ProductLines: maxCodeLines, TestLines: 0, Branch: "main", CommitSha: "abc", Note: "first"})
	newer := create(own, PreparedCodeLineInput{ProductLines: 120, TestLines: 80, Branch: "topic"})
	same(older, CodeLineRecord{ID: older.ID, ProjectID: own, ProductLines: maxCodeLines, Branch: "main", CommitSha: "abc", Note: "first",
		CreatedByUserID: user.ID, CreatedByName: displayName, CreatedAt: older.CreatedAt})
	got := list(own)
	if len(got) != 2 {
		t.Fatalf("list = %+v", got)
	}
	same(got[0], newer)
	same(got[1], older)

	var ids []int64
	for i := 0; i <= codeLineListLimit; i++ {
		ids = append(ids, create(limit, PreparedCodeLineInput{Branch: fmt.Sprintf("b%d", i)}).ID)
	}
	if got := list(limit); len(got) != codeLineListLimit || got[0].ID != ids[len(ids)-1] || got[len(got)-1].ID != ids[1] {
		t.Errorf("len %d, want the newest %d", len(got), codeLineListLimit)
	}

	if err := store.DeleteCodeLineRecord(ctx, other, older.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete from another project: %v, want ErrNotFound", err)
	}
	if err := store.DeleteCodeLineRecord(ctx, own, older.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteCodeLineRecord(ctx, own, older.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v, want ErrNotFound", err)
	}
	if left := list(own); len(left) != 1 || left[0].ID != newer.ID {
		t.Errorf("after delete: %+v", left)
	}
	for name, ids := range map[string][2]int64{"unknown project": {999999, user.ID}, "unknown user": {own, 999999}} {
		if _, err := store.CreateCodeLineRecord(ctx, ids[0], ids[1], PreparedCodeLineInput{Branch: "x"}); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", name, err)
		}
	}
}

func TestMemoryCodeLineRepositoryContract(t *testing.T) {
	runCodeLineRepositoryContract(t, fresh())
}

func TestMySQLCodeLineRepositoryContract(t *testing.T) {
	runCodeLineRepositoryContract(t, MySQLRepository{DB: mysqlTestDB(t, "")})
}
