// rewrite-origins replaces local dev board URLs in selected text columns with PUBLIC_ORIGIN.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"scrumboard/internal/kanban"
	"scrumboard/internal/mysqlconfig"
)

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: rewrite-origins [--dry-run]

Replaces http://127.0.0.1:4200 and http://localhost:4200 (optional trailing slash)
in cards.description, cards.title, item_history.note, item_history.evidence_url,
and command_templates.template with PUBLIC_ORIGIN (trailing slash stripped).

Environment:
  PUBLIC_ORIGIN (required)   Target origin, e.g. https://example.run.app
  KANBAN_IMPORT_DSN          Full MySQL DSN (same as import-history CLI)
  Or DB_USER, DB_PASSWORD, DB_NAME, DB_ADDRESS, DB_SOCKET, DB_TLS (same as API server)

Flags:
  --dry-run                  Count matches only; no updates (exit 0 when successful)

`)
}

// finishRewrite moves the board revision after a rewrite that ran for real, so a running server
// does not keep answering 304 from before it. A dry run and a failed run change nothing and leave
// it alone. A run that matched nothing still moves it: it is cheap, and not worth a special case.
// The move is best effort: the rewrite is already committed, and the server moves the revision
// again when it starts.
func finishRewrite(ctx context.Context, repo kanban.BoardRevisioner, dryRun bool, rewriteErr error) error {
	if rewriteErr != nil || dryRun {
		return rewriteErr
	}
	kanban.BumpBoardRevisionBestEffort(ctx, repo)
	return nil
}

func run(getenv func(string) string, args []string) error {
	return runWithOpen(getenv, args, sql.Open)
}

func runWithOpen(getenv func(string) string, args []string, openDB func(string, string) (*sql.DB, error)) error {
	fs := flag.NewFlagSet("rewrite-origins", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	dryRun := fs.Bool("dry-run", false, "count matches without updating the database")
	fs.Usage = usage
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("invalid arguments")
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	target, err := kanban.ValidateRewriteTarget(getenv("PUBLIC_ORIGIN"))
	if err != nil {
		return err
	}
	cfg, err := mysqlconfig.ForCLI(getenv)
	if err != nil {
		return err
	}
	db, err := openDB("mysql", cfg.FormatDSN())
	if err != nil {
		return fmt.Errorf("database unavailable")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		return fmt.Errorf("database unavailable")
	}
	repo := kanban.MySQLRepository{DB: db}
	matches, updates, err := repo.RewriteLocalBoardOrigins(ctx, target, *dryRun)
	if err = finishRewrite(ctx, repo, *dryRun, err); err != nil {
		return err
	}
	if *dryRun {
		fmt.Printf("Dry run: %d matches (no updates).\n", matches)
	} else {
		fmt.Printf("Matched %d rows; updated %d rows.\n", matches, updates)
	}
	return nil
}

func main() {
	if err := run(os.Getenv, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
