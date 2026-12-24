package kanban

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// maxItemSearchMatches is how many matches the project chat looks at. The query reads one
// more row, so that "there are more than this" is known without counting everything.
const maxItemSearchMatches = 200

// ItemSearch is the filter and order of SearchProjectItems. The zero value matches every
// living (not trashed) item of the project that any member may view, newest update first.
type ItemSearch struct {
	// Terms are ANDed. Each one is a case-insensitive substring of the title, description,
	// or solution (and comment body unless OmitCommentMatch); a term like "12" or "#12"
	// also matches the item number unless OmitNumberMatch is set.
	Terms           []string
	OmitNumberMatch bool
	// ColumnIDs keeps only items in one of those columns. Empty = no filter.
	ColumnIDs []int64
	// Assignee keeps only items whose assignee equals it (case-insensitive). Empty = no filter.
	Assignee string
	// DueFrom keeps items due at or after this instant; DueTo keeps items due before this
	// instant (exclusive). Either one drops items without a due date.
	DueFrom, DueTo *time.Time
	// DoneFrom keeps items whose done_at is at or after this instant; DoneTo keeps items whose
	// done_at is before this instant (exclusive). Either one drops items without done_at.
	DoneFrom, DoneTo *time.Time
	// SortByDue orders by due date (soonest first, items without one last) instead of by update time.
	SortByDue bool
	// LabelKeys keeps only items that carry every one of these labels (AND). They are LabelNameKeys:
	// the same name has another id in each project.
	LabelKeys []string
	// Viewer is who the search is for: only items this user may view are matched.
	Viewer ItemSearchViewer
	// FetchLimit is how many leading rows to read (0 = maxItemSearchMatches+1, capped there).
	// No SQL OFFSET: callers that need a page pass a window covering offset+limit+1.
	FetchLimit int
	// OmitCommentMatch skips comment-body LIKE. The SQL builder always sets it when projectID is 0 (every project).
	OmitCommentMatch bool
}

// ItemSearchViewer is the logged-in, enabled user a search is for (the project chat has no
// anonymous callers). The zero value may view nothing.
type ItemSearchViewer struct {
	UserID   int64
	Admin    bool
	Projects projectAccess
}

// itemSearchViewer is the viewer of a search run for user.
func itemSearchViewer(user *User) ItemSearchViewer {
	if user == nil {
		return ItemSearchViewer{}
	}
	return ItemSearchViewer{UserID: user.ID, Admin: user.Role == RoleAdmin, Projects: user.projects()}
}

// itemSearchViewSQL is CanView (item_acl.go) as a condition on items c, for a logged-in,
// enabled viewer. It must mean exactly the same; the MySQL test compares the two case by case.
//   - public and open (an empty value reads as open): every such viewer.
//   - restricted: an admin, the creator, or a user with a view or edit entry in item_acl_entries.
//   - any other stored value: nobody.
//   - whatever the value: only items of the projects the viewer may use.
//
// The values are compared byte by byte (the columns' collation ignores case, CanView does not).
func itemSearchViewSQL(v ItemSearchViewer) (string, []any) {
	const (
		access     = "c.view_access COLLATE utf8mb4_0900_bin"
		everyone   = access + " IN ('" + ViewAccessPublic + "','" + ViewAccessOpen + "','')"
		restricted = access + "='" + ViewAccessRestricted + "'"
	)
	project, args := "", []any(nil)
	if except := v.Projects.exceptIDs(); v.Projects.all && len(except) > 0 {
		project, args = "c.project_id NOT IN ("+placeholders(len(except))+") AND ", int64Args(except)
	}
	if !v.Projects.all {
		ids := v.Projects.sortedIDs()
		if len(ids) == 0 {
			return "FALSE", nil
		}
		project, args = "c.project_id IN ("+placeholders(len(ids))+") AND ", int64Args(ids)
	}
	if v.Admin {
		return "(" + project + "(" + everyone + " OR " + restricted + "))", args
	}
	return "(" + project + "(" + everyone + " OR (" + restricted + " AND (c.created_by_user_id=?" +
		" OR EXISTS (SELECT 1 FROM item_acl_entries e WHERE e.item_id=c.id AND e.user_id=?" +
		" AND e.capability COLLATE utf8mb4_0900_bin IN ('" + ACLCapabilityView + "','" + ACLCapabilityEdit + "'))))))", append(args, v.UserID, v.UserID)
}

func itemSearchFetchLimit(s ItemSearch) int {
	if s.FetchLimit > 0 {
		return clampItemSearchFetch(s.FetchLimit)
	}
	return maxItemSearchMatches + 1
}

// clampItemSearchFetch caps a requested fetch size to maxItemSearchMatches+1.
func clampItemSearchFetch(n int) int {
	if n < 1 {
		return 1
	}
	if n > maxItemSearchMatches+1 {
		return maxItemSearchMatches + 1
	}
	return n
}

// shapeItemSearchList mirrors cardListFields for in-memory search: truncate description, clear solution.
func shapeItemSearchList(it Item) Item {
	if r := []rune(it.Description); len(r) > listDescriptionRunes {
		it.Description = string(r[:listDescriptionRunes])
	}
	it.Solution = ""
	return it
}

// itemSearchFromWhere builds the FROM (items joined to item_numbers, which a number term needs), the
// WHERE and its arguments. The list query and the count query both use it, so they cannot disagree
// about what matches.
//
// projectID > 0 limits to that project; 0 means every project (cross-project search).
// LIKE uses the default escape character (backslash).
//
// Who may view an item is decided here, before the LIMIT: a match the viewer may not see takes
// none of the rows, so neither the row count nor "there are more" says anything about it.
//
// OmitCommentMatch skips comment-body matches, and is always on across every project (latency), so the
// list and the count agree on that too.
func itemSearchFromWhere(projectID int64, s ItemSearch) (string, []any) {
	if projectID == 0 {
		s.OmitCommentMatch = true
	}
	var b strings.Builder
	b.WriteString(numberedCards + " WHERE c.deleted_at IS NULL")
	args := []any{}
	if projectID > 0 {
		b.WriteString(" AND c.project_id=?")
		args = append(args, projectID)
	}
	viewSQL, viewArgs := itemSearchViewSQL(s.Viewer)
	b.WriteString(" AND " + viewSQL)
	args = append(args, viewArgs...)
	if len(s.ColumnIDs) > 0 {
		b.WriteString(" AND c.column_id IN (" + placeholders(len(s.ColumnIDs)) + ")")
		args = append(args, int64Args(s.ColumnIDs)...)
	}
	if s.Assignee != "" {
		b.WriteString(" AND LOWER(c.assignee)=LOWER(?)")
		args = append(args, s.Assignee)
	}
	if s.DueFrom != nil {
		b.WriteString(" AND c.due_at>=?")
		args = append(args, s.DueFrom.UTC())
	}
	if s.DueTo != nil {
		b.WriteString(" AND c.due_at<?")
		args = append(args, s.DueTo.UTC())
	}
	if s.DoneFrom != nil {
		b.WriteString(" AND c.done_at>=?")
		args = append(args, s.DoneFrom.UTC())
	}
	if s.DoneTo != nil {
		b.WriteString(" AND c.done_at<?")
		args = append(args, s.DoneTo.UTC())
	}
	for _, key := range s.LabelKeys {
		b.WriteString(" AND EXISTS (SELECT 1 FROM item_labels il JOIN labels l ON l.id=il.label_id WHERE il.item_id=c.id AND l.project_id=c.project_id AND l.name_key=?)")
		args = append(args, key)
	}
	for _, term := range s.Terms {
		pattern := "%" + escapeLike(term) + "%"
		b.WriteString(" AND (c.title LIKE ? OR c.description LIKE ? OR c.solution LIKE ?")
		args = append(args, pattern, pattern, pattern)
		if !s.OmitCommentMatch {
			b.WriteString(" OR EXISTS (SELECT 1 FROM item_comments m WHERE m.item_id=c.id AND m.body LIKE ?)")
			args = append(args, pattern)
		}
		if number, ok := searchTermNumber(term); ok && !s.OmitNumberMatch {
			b.WriteString(" OR n.item_number=?")
			args = append(args, number)
		}
		b.WriteString(")")
	}
	return b.String(), args
}

// projectItemSearchSQL builds the search query over itemSearchFromWhere: ordered, and cut at the fetch limit.
// Columns are cardListFields (list-shaped).
func projectItemSearchSQL(projectID int64, s ItemSearch) (string, []any) {
	fromWhere, args := itemSearchFromWhere(projectID, s)
	var b strings.Builder
	b.WriteString("SELECT " + cardListFields + fromWhere)
	if s.SortByDue {
		b.WriteString(" ORDER BY c.due_at IS NULL, c.due_at ASC, c.id ASC")
	} else {
		b.WriteString(" ORDER BY c.updated_at DESC, c.id DESC")
	}
	fmt.Fprintf(&b, " LIMIT %d", itemSearchFetchLimit(s))
	return b.String(), args
}

// itemSearchCountSQL counts what projectItemSearchSQL would match, without the order and the limit.
func itemSearchCountSQL(projectID int64, s ItemSearch) (string, []any) {
	fromWhere, args := itemSearchFromWhere(projectID, s)
	return "SELECT COUNT(*)" + fromWhere, args
}

// CountItemSearch is how many items SearchProjectItems (projectID > 0) or SearchViewableItems
// (projectID 0) would match, whatever the fetch limit.
func (r MySQLRepository) CountItemSearch(ctx context.Context, projectID int64, s ItemSearch) (int, error) {
	query, args := itemSearchCountSQL(projectID, s)
	var n int
	if err := r.DB.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count project items: %w", err)
	}
	return n, nil
}

// SearchProjectItems filters and orders the project's living items (archived ones included,
// trashed ones not) that s.Viewer may view. Row count follows s.FetchLimit (default max+1).
func (r MySQLRepository) SearchProjectItems(ctx context.Context, projectID int64, s ItemSearch) ([]Item, error) {
	return r.searchItems(ctx, projectID, s)
}

// SearchViewableItems is SearchProjectItems across every project (no project_id filter).
// Comment-body matches are always omitted (latency for cross-project search).
func (r MySQLRepository) SearchViewableItems(ctx context.Context, s ItemSearch) ([]Item, error) {
	return r.searchItems(ctx, 0, s)
}

func (r MySQLRepository) searchItems(ctx context.Context, projectID int64, s ItemSearch) ([]Item, error) {
	query, args := projectItemSearchSQL(projectID, s)
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search project items: %w", err)
	}
	defer rows.Close()
	out := make([]Item, 0)
	for rows.Next() {
		item, err := scanCard(rows)
		if err != nil {
			return nil, fmt.Errorf("scan searched item: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search project items: %w", err)
	}
	rows.Close()
	if err := attachLabels(ctx, r.DB, out); err != nil {
		return nil, fmt.Errorf("attach labels of searched items: %w", err)
	}
	return out, nil
}
