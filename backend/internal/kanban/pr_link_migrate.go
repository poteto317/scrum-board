package kanban

import (
	"context"
	"fmt"
)

// InitializePRLinks is additive for card/number data. It migrates the old
// single-URL schema (item_id PK) to multi-row (item_id, position).
// MySQL DDL auto-commits, so a crashed RENAME can leave item_pr_links__new
// behind; the next boot recovers that table before creating an empty one.
func (r MySQLRepository) InitializePRLinks(ctx context.Context) error {
	var locked int
	if err := r.DB.QueryRowContext(ctx, "SELECT GET_LOCK('scrumboard_item_pr_links_migrate', 30)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return fmt.Errorf("item_pr_links migrate lock busy")
	}
	defer r.DB.ExecContext(ctx, "SELECT RELEASE_LOCK('scrumboard_item_pr_links_migrate')")

	hasMain, err := r.tableExists(ctx, "item_pr_links")
	if err != nil {
		return err
	}
	hasNew, err := r.tableExists(ctx, "item_pr_links__new")
	if err != nil {
		return err
	}
	// Resume after DROP+failed RENAME: only __new remains with migrated rows.
	if !hasMain && hasNew {
		if _, err = r.DB.ExecContext(ctx, "RENAME TABLE item_pr_links__new TO item_pr_links"); err != nil {
			return err
		}
		return r.ensurePRURLLookupIndex(ctx)
	}
	if !hasMain {
		if _, err = r.DB.ExecContext(ctx, cardPRLinksDDL); err != nil {
			return err
		}
		return r.ensurePRURLLookupIndex(ctx)
	}
	ready, err := r.columnExists(ctx, "item_pr_links", "position")
	if err != nil {
		return err
	}
	if ready {
		if hasNew {
			if _, err = r.DB.ExecContext(ctx, "DROP TABLE item_pr_links__new"); err != nil {
				return err
			}
		}
		return r.ensurePRURLLookupIndex(ctx)
	}
	// Leftover __new from a previous attempt: drop and rebuild so copy is complete.
	if hasNew {
		if _, err = r.DB.ExecContext(ctx, "DROP TABLE item_pr_links__new"); err != nil {
			return err
		}
	}
	if _, err = r.DB.ExecContext(ctx, cardPRLinksNewDDL); err != nil {
		return err
	}
	if _, err = r.DB.ExecContext(ctx, `
INSERT INTO item_pr_links__new (item_id, position, pr_url)
SELECT item_id, 0, pr_url FROM item_pr_links WHERE pr_url <> ''`); err != nil {
		return fmt.Errorf("migrate item_pr_links: %w", err)
	}
	// Swap: keep __new if RENAME fails after DROP (recovered on next boot).
	if _, err = r.DB.ExecContext(ctx, "DROP TABLE item_pr_links"); err != nil {
		return err
	}
	if _, err = r.DB.ExecContext(ctx, "RENAME TABLE item_pr_links__new TO item_pr_links"); err != nil {
		return err
	}
	return r.ensurePRURLLookupIndex(ctx)
}

func (r MySQLRepository) ensurePRURLLookupIndex(ctx context.Context) error {
	return r.addIndexIfMissing(ctx, "item_pr_links", "idx_item_pr_links_pr_url", `ALTER TABLE item_pr_links ADD INDEX idx_item_pr_links_pr_url (pr_url)`)
}
