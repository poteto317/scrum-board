package kanban

// The same checks run against memoryRepo and MySQLRepository, so the test fake cannot drift from
// the store that production uses.

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

type coverageContractFixture struct {
	projectID      int64
	otherProjectID int64
	emptyProjectID int64 // never gets a record
	limitProjectID int64 // receives more records than a list returns
	userID         int64
	userName       string
	missingProject int64
	missingUser    int64
	rename         func(t *testing.T, name string)
}

// contractPackages is both the input and the expectation. Each call returns a new slice, because
// both implementations return the input slice from Create.
func contractPackages() []CoveragePackage {
	return []CoveragePackage{
		{Name: "zeta", Percent: 12.5, Kind: CoveragePackageKindFile},
		{Name: "alpha", Percent: 99, Kind: CoveragePackageKindComponent},
		{Name: "mid", Percent: 0, Kind: CoveragePackageKindDirectory},
	}
}

// sameRecord compares every field; times are compared as instants.
func sameRecord(t *testing.T, what string, got, want CoverageRecord) {
	t.Helper()
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("%s: createdAt = %v, want %v", what, got.CreatedAt, want.CreatedAt)
	}
	got.CreatedAt = want.CreatedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: record = %+v, want %+v", what, got, want)
	}
}

func checkCoverageRepositoryContract(t *testing.T, repo CoverageRepository, f coverageContractFixture) {
	ctx := context.Background()
	create := func(t *testing.T, project int64, in PreparedCoverageInput) CoverageRecord {
		t.Helper()
		rec, err := repo.CreateCoverageRecord(ctx, project, f.userID, in)
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	list := func(t *testing.T, project int64) []CoverageRecord {
		t.Helper()
		got, err := repo.ListCoverageRecords(ctx, project)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	older := create(t, f.projectID, PreparedCoverageInput{Percent: 41.5, Branch: "main", CommitSha: "abc123", Note: "first", Packages: contractPackages()})
	newer := create(t, f.projectID, PreparedCoverageInput{Percent: 80, Branch: "topic", CommitSha: "def456", Note: "second"})

	t.Run("create", func(t *testing.T) {
		want := CoverageRecord{ID: older.ID, ProjectID: f.projectID, Percent: 41.5, Branch: "main", CommitSha: "abc123", Note: "first",
			Packages: contractPackages(), PackageCount: 3, CreatedByUserID: f.userID, CreatedByName: f.userName, CreatedAt: older.CreatedAt}
		if older.ID <= 0 || older.CreatedAt.IsZero() {
			t.Errorf("id %d, createdAt %v", older.ID, older.CreatedAt)
		}
		sameRecord(t, "created", older, want)
		if newer.Packages == nil || len(newer.Packages) != 0 || newer.PackageCount != 0 {
			t.Errorf("no breakdown: %#v, count %d", newer.Packages, newer.PackageCount)
		}
	})

	t.Run("get", func(t *testing.T) {
		got, err := repo.GetCoverageRecord(ctx, f.projectID, older.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := older
		want.Packages = contractPackages()
		sameRecord(t, "read", got, want)
		empty, err := repo.GetCoverageRecord(ctx, f.projectID, newer.ID)
		if err != nil {
			t.Fatal(err)
		}
		sameRecord(t, "read without breakdown", empty, newer)
		for name, ids := range map[string][2]int64{"another project": {f.otherProjectID, older.ID}, "unknown id": {f.projectID, older.ID + 100000}} {
			if _, err := repo.GetCoverageRecord(ctx, ids[0], ids[1]); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: %v, want ErrNotFound", name, err)
			}
		}
	})

	listRow := func(rec CoverageRecord) CoverageRecord {
		rec.Packages = []CoveragePackage{}
		return rec
	}

	t.Run("list", func(t *testing.T) {
		got := list(t, f.projectID)
		if len(got) != 2 {
			t.Fatalf("list = %+v", got)
		}
		sameRecord(t, "first row", got[0], listRow(newer))
		sameRecord(t, "second row", got[1], listRow(older))
		if empty := list(t, f.emptyProjectID); empty == nil || len(empty) != 0 {
			t.Errorf("empty project: %#v", empty)
		}
	})

	t.Run("list limit", func(t *testing.T) {
		var ids []int64
		for i := 0; i <= coverageListLimit; i++ {
			ids = append(ids, create(t, f.limitProjectID, PreparedCoverageInput{Percent: 1, Branch: fmt.Sprintf("b%d", i)}).ID)
		}
		got := list(t, f.limitProjectID)
		if len(got) != coverageListLimit || got[0].ID != ids[len(ids)-1] || got[len(got)-1].ID != ids[1] {
			t.Errorf("len %d, want the newest %d", len(got), coverageListLimit)
		}
	})

	t.Run("rename", func(t *testing.T) {
		f.rename(t, "renamed")
		got, err := repo.GetCoverageRecord(ctx, f.projectID, older.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.CreatedByName != "renamed" {
			t.Errorf("get after rename: %q", got.CreatedByName)
		}
		for _, row := range list(t, f.projectID) {
			if row.CreatedByName != "renamed" {
				t.Errorf("list after rename: %q", row.CreatedByName)
			}
		}
	})

	t.Run("delete", func(t *testing.T) {
		elsewhere := create(t, f.otherProjectID, PreparedCoverageInput{Percent: 2, Branch: "elsewhere"})
		if err := repo.DeleteCoverageRecord(ctx, f.otherProjectID, older.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete from another project: %v, want ErrNotFound", err)
		}
		if err := repo.DeleteCoverageRecord(ctx, f.projectID, older.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.GetCoverageRecord(ctx, f.projectID, older.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("read after delete: %v, want ErrNotFound", err)
		}
		if err := repo.DeleteCoverageRecord(ctx, f.projectID, older.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("second delete: %v, want ErrNotFound", err)
		}
		// Only that record is gone.
		for project, id := range map[int64]int64{f.projectID: newer.ID, f.otherProjectID: elsewhere.ID} {
			if left := list(t, project); len(left) != 1 || left[0].ID != id {
				t.Errorf("project %d after delete: %+v, want only %d", project, left, id)
			}
		}
	})

	// Keep last: a refused create that stores a row anyway must not disturb the count checks above.
	t.Run("refused create", func(t *testing.T) {
		before := len(list(t, f.projectID))
		in := PreparedCoverageInput{Percent: 1, Branch: "refused"}
		for name, ids := range map[string][2]int64{"unknown project": {f.missingProject, f.userID}, "unknown user": {f.projectID, f.missingUser}} {
			if _, err := repo.CreateCoverageRecord(ctx, ids[0], ids[1], in); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: %v, want ErrNotFound", name, err)
			}
		}
		if after := len(list(t, f.projectID)); after != before {
			t.Errorf("records after refused creates: %d, want %d", after, before)
		}
		if got := list(t, f.missingProject); len(got) != 0 {
			t.Errorf("unknown project has records: %+v", got)
		}
	})
}

type coverageContractStore interface {
	CoverageRepository
	CreateProject(context.Context, string) (Project, error)
	UpdateUser(context.Context, int64, UserPatch, int64) (User, error)
}

func runCoverageRepositoryContract(t *testing.T, store coverageContractStore) {
	t.Helper()
	ctx := context.Background()
	project := func(name string) int64 {
		p, err := store.CreateProject(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	// A display name that differs from the login name, so a store that reads the wrong one fails.
	displayName := "Contract Tester"
	user, err := store.UpdateUser(ctx, 1, UserPatch{DisplayName: &displayName}, 1)
	if err != nil {
		t.Fatal(err)
	}
	checkCoverageRepositoryContract(t, store, coverageContractFixture{
		projectID:      project("coverage-contract"),
		otherProjectID: project("coverage-other"),
		emptyProjectID: project("coverage-empty"),
		limitProjectID: project("coverage-limit"),
		userID:         user.ID,
		userName:       user.DisplayName,
		missingProject: 999999,
		missingUser:    999999,
		rename: func(t *testing.T, name string) {
			if _, err := store.UpdateUser(ctx, user.ID, UserPatch{DisplayName: &name}, user.ID); err != nil {
				t.Fatal(err)
			}
		},
	})
}

func TestCoverageRepositoryContractMemory(t *testing.T) {
	runCoverageRepositoryContract(t, fresh())
}

func TestCoverageRepositoryContractMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	runCoverageRepositoryContract(t, MySQLRepository{DB: db})
}
