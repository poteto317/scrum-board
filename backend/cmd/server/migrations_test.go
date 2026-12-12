package main

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"scrumboard/internal/kanban"
)

// startupOrder is the order run() called the migrations in before they became a list.
var startupOrder = []string{
	"RenameCardTablesToItems",
	"RenameCardColumnsToItems",
	"InitializeItemPositions",
	"InitializeItemOffsetY",
	"InitializeProjects",
	"InitializeSprints",
	"InitializeRecurringRules",
	"InitializeCoverageRecords",
	"InitializePerfRecords",
	"InitializeBoardSettings",
	"InitializeBacklogPositions",
	"InitializePRLinks",
	"InitializeRelatedItems",
	"InitializeLabels",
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
	"InitializeProjectAIChat",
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
