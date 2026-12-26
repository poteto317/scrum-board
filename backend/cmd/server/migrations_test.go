package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"scrumboard/internal/kanban"
)

// startupOrder is the order the migrations must run in. Add a new migration here as well as to
// migrationSteps.
var startupOrder = []string{
	"RenameCardTablesToItems",
	"RenameCardColumnsToItems",
	"InitializeItemPositions",
	"InitializeItemOffsetY",
	"InitializeProjects",
	"InitializeProjectTechDocs",
	"InitializeSprints",
	"InitializeRecurringRules",
	"InitializeColumnScopes",
	"InitializeCoverageRecords",
	"InitializeCodeLineRecords",
	"InitializePerfRecords",
	"InitializeBoardSettings",
	"InitializeBacklogPositions",
	"InitializePRLinks",
	"InitializeRelatedItems",
	"InitializeLabels",
	"InitializeLabelProjects",
	"InitializeNumbers",
	"InitializeAssignee",
	"InitializeCloseReason",
	"InitializeDueAt",
	"InitializeDeletedAt",
	"InitializeItemSearchIndexes",
	"InitializeSolution",
	"InitializeFavorite",
	"InitializeArchive",
	"InitializeHistory",
	"InitializeCommandTemplates",
	"InitializeItemTemplates",
	"InitializeRoadmapNodes",
	"InitializeItemCommandTemplates",
	"InitializeListFilter",
	"InitializeHeaderMenu",
	"InitializeWeeklyReports",
	"InitializeComments",
	"InitializeAIChat",
	"InitializeUsers",
	"InitializeProjectMembers",
	"InitializeProjectInvitations",
	"InitializeUserActiveProjects",
	"InitializeUserHiddenProjects",
	"InitializeUserAIDailyUsage",
	"InitializeAISelfSignUpUsage",
	"InitializeUserSignups",
	"InitializeTrialUsers",
	"InitializeUserViewSettings",
	"InitializeProjectAIChat",
	"InitializeColumnProjects",
	"InitializeSessions",
	"InitializeUserAPIKeys",
	"InitializeSecurityAuditEvents",
	"EnsureSessionIDsHashed",
	"InitializeItemACL",
	"InitializeItemAttachments",
	"InitializeBoardRevision",
	"SeedAdminFromEnv",
}

func TestMigrationStepsKeepTheStartupOrder(t *testing.T) {
	var got []string
	for _, step := range migrationSteps(kanban.MySQLRepository{}, func(string) string { return "" }) {
		got = append(got, step.name)
	}
	if !slices.Equal(got, startupOrder) {
		t.Errorf("steps = %q\nwant %q", got, startupOrder)
	}
}

func TestEachMigrationStepCallsTheMethodItIsNamedAfter(t *testing.T) {
	// Nothing listens on port 1: a step that reaches the database fails at once.
	db, err := sql.Open("mysql", "nobody:x@tcp(127.0.0.1:1)/none")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, step := range migrationSteps(kanban.MySQLRepository{DB: db}, func(string) string { return "" }) {
		if step.name == "SeedAdminFromEnv" { // a closure, so it is checked by what it does
			if err := step.run(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "count users:") {
				t.Errorf("%s: err = %v, want the user count to fail", step.name, err)
			}
			continue
		}
		method := strings.TrimSuffix(runtime.FuncForPC(reflect.ValueOf(step.run).Pointer()).Name(), "-fm")
		if !strings.HasSuffix(method, ".MySQLRepository."+step.name) {
			t.Errorf("step %s runs %s", step.name, method)
		}
	}
}

// noUsers is a database whose every query answers a count of zero.
type noUsers struct{}

func (noUsers) Connect(context.Context) (driver.Conn, error) { return noUsers{}, nil }
func (noUsers) Driver() driver.Driver                        { return nil }
func (noUsers) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("read only") }
func (noUsers) Close() error                                 { return nil }
func (noUsers) Begin() (driver.Tx, error)                    { return nil, errors.New("read only") }
func (noUsers) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &zeroRow{}, nil
}

type zeroRow struct{ read bool }

func (*zeroRow) Columns() []string { return []string{"count"} }
func (*zeroRow) Close() error      { return nil }
func (r *zeroRow) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read, dest[0] = true, int64(0)
	return nil
}

func TestSeedAdminStepReadsTheGivenEnvironment(t *testing.T) {
	db := sql.OpenDB(noUsers{})
	defer db.Close()
	var asked []string
	getenv := func(key string) string { asked = append(asked, key); return "" }
	steps := migrationSteps(kanban.MySQLRepository{DB: db}, getenv)
	i := slices.IndexFunc(steps, func(s migrationStep) bool { return s.name == "SeedAdminFromEnv" })
	if i < 0 {
		t.Fatal("no SeedAdminFromEnv step")
	}
	// With nothing set the seed refuses before it writes; only the lookups matter here.
	if err := steps[i].run(t.Context()); err == nil {
		t.Fatal("seeding without credentials succeeded")
	}
	for _, key := range []string{"AUTH_USER", "ADMIN_INITIAL_PASSWORD"} {
		if !slices.Contains(asked, key) {
			t.Errorf("getenv was asked for %q, not %s", asked, key)
		}
	}
}

func TestRunMigrationsStopsAtTheFirstFailureAndNamesIt(t *testing.T) {
	boom := errors.New("boom")
	var ran []string
	step := func(name string, err error) migrationStep {
		return migrationStep{name, func(context.Context) error { ran = append(ran, name); return err }}
	}
	err := runMigrations(t.Context(), []migrationStep{step("first", nil), step("second", boom), step("third", nil)})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "second") {
		t.Errorf("err = %v, want boom named after the second step", err)
	}
	if want := []string{"first", "second"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

func TestRunMigrationsRunsEveryStepInOrder(t *testing.T) {
	var ran []string
	step := func(name string) migrationStep {
		return migrationStep{name, func(context.Context) error { ran = append(ran, name); return nil }}
	}
	if err := runMigrations(t.Context(), []migrationStep{step("first"), step("second")}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"first", "second"}; !slices.Equal(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}
