package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRun_EmptyPublicOrigin(t *testing.T) {
	err := run(func(string) string { return "" }, nil)
	if err == nil || !strings.Contains(err.Error(), "PUBLIC_ORIGIN") {
		t.Fatalf("err=%v", err)
	}
}

func TestRun_UnexpectedArgs(t *testing.T) {
	err := run(func(k string) string {
		if k == "PUBLIC_ORIGIN" {
			return "https://x.example"
		}
		return ""
	}, []string{"extra"})
	if err == nil || !strings.Contains(err.Error(), "unexpected") {
		t.Fatalf("err=%v", err)
	}
}

func TestRun_InvalidFlag(t *testing.T) {
	err := run(func(k string) string {
		if k == "PUBLIC_ORIGIN" {
			return "https://x.example"
		}
		return ""
	}, []string{"-unknown"})
	if err == nil || !strings.Contains(err.Error(), "invalid arguments") {
		t.Fatalf("err=%v", err)
	}
}

func TestRun_DatabaseUnavailable(t *testing.T) {
	if os.Getenv("KANBAN_IMPORT_DSN") != "" {
		t.Skip("KANBAN_IMPORT_DSN is set")
	}
	err := run(func(k string) string {
		switch k {
		case "PUBLIC_ORIGIN":
			return "https://x.example"
		case "DB_ADDRESS":
			return "127.0.0.1:1"
		}
		return ""
	}, []string{"--dry-run"})
	if err == nil || !strings.Contains(err.Error(), "database unavailable") {
		t.Fatalf("err=%v", err)
	}
}

func TestRun_DryRunZeroMatchesExitOK(t *testing.T) {
	dsn := os.Getenv("KANBAN_TEST_DSN")
	if dsn == "" {
		t.Skip("KANBAN_TEST_DSN unset")
	}
	// The kanban package resets the shared schema concurrently. Temporary
	// tables belong to this connection and start empty even on a fresh DB.
	openFixture := func(driver, dsn string) (*sql.DB, error) {
		db, err := sql.Open(driver, dsn)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		for _, ddl := range []string{
			"CREATE TEMPORARY TABLE items (description TEXT, solution TEXT, title TEXT)",
			"CREATE TEMPORARY TABLE item_history (note TEXT, evidence_url TEXT)",
			"CREATE TEMPORARY TABLE command_templates (template TEXT)",
		} {
			if _, err := db.ExecContext(t.Context(), ddl); err != nil {
				db.Close()
				t.Fatal(err)
			}
		}
		return db, nil
	}
	err := runWithOpen(func(k string) string {
		switch k {
		case "PUBLIC_ORIGIN":
			return "https://prod.example"
		case "KANBAN_IMPORT_DSN":
			return dsn
		}
		return ""
	}, []string{"--dry-run"}, openFixture)
	if err != nil {
		t.Fatalf("expected exit 0 path (nil err), got %v", err)
	}
}

type revisionSpy struct {
	bumps   int
	bumpErr error
}

func (s *revisionSpy) BoardRevision(context.Context) (int64, error) { return int64(s.bumps), nil }
func (s *revisionSpy) BumpBoardRevision(context.Context) error {
	s.bumps++
	return s.bumpErr
}

func TestFinishRewriteMovesTheRevisionOnlyForARealSuccessfulRun(t *testing.T) {
	boom := errors.New("rewrite failed")
	cases := []struct {
		name      string
		dryRun    bool
		err       error
		wantBumps int
	}{
		{"real run", false, nil, 1},
		{"dry run", true, nil, 0},
		{"failed run", false, boom, 0},
	}
	for _, tc := range cases {
		spy := &revisionSpy{}
		err := finishRewrite(t.Context(), spy, tc.dryRun, tc.err)
		if !errors.Is(err, tc.err) || spy.bumps != tc.wantBumps {
			t.Fatalf("%s: err=%v bumps=%d, want bumps=%d", tc.name, err, spy.bumps, tc.wantBumps)
		}
	}
	broken := &revisionSpy{bumpErr: errors.New("no table")}
	if err := finishRewrite(t.Context(), broken, false, nil); err != nil {
		t.Fatalf("a failed bump must not fail a committed rewrite: %v", err)
	}
}
