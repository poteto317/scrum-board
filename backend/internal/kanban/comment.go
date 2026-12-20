package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxCommentAuthorLen   = 60
	maxCommentBodyLen     = 4000
	commentListPageSize   = 50
	commentListFetchLimit = commentListPageSize + 1
)

// Comment is one flat note on an item (Notion-like page comment).
type Comment struct {
	ID              int64     `json:"id"`
	ItemID          int64     `json:"itemId"`
	Author          string    `json:"author"`
	Body            string    `json:"body"`
	CreatedByUserID *int64    `json:"createdByUserId,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// CommentPage is one page of comments (history-style nextBefore).
type CommentPage struct {
	Comments   []Comment `json:"comments"`
	NextBefore int64     `json:"nextBefore"`
}

// commentAuthorFromUser is the display snapshot stored in author at create time.
func commentAuthorFromUser(u User) (string, bool) {
	raw := strings.TrimSpace(u.DisplayName)
	if raw == "" {
		raw = strings.TrimSpace(u.LoginName)
	}
	return NormalizeCommentAuthor(raw)
}

// canModifyComment allows admin or the comment's creator. Legacy rows (no creator) are admin-only.
func canModifyComment(u User, c Comment) bool {
	if u.Role == RoleAdmin {
		return true
	}
	if c.CreatedByUserID == nil {
		return false
	}
	return *c.CreatedByUserID == u.ID
}

// NormalizeCommentAuthor trims and accepts empty (anonymous). ok is false when too long or control chars.
func NormalizeCommentAuthor(raw string) (value string, ok bool) {
	value = strings.TrimSpace(raw)
	if utf8.RuneCountInString(value) > maxCommentAuthorLen {
		return "", false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return value, true
}

// NormalizeCommentBody trims; empty after trim is invalid. ok is false when empty, too long, or control chars.
func NormalizeCommentBody(raw string) (value string, ok bool) {
	value = strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	if utf8.RuneCountInString(value) > maxCommentBodyLen {
		return "", false
	}
	for _, r := range value {
		// Allow newline / carriage return so textarea multiline bodies work.
		if unicode.IsControl(r) && r != '\n' && r != '\r' {
			return "", false
		}
	}
	return value, true
}

// ListComments returns up to the newest commentListPageSize comments in ASC order (AI / internal).
func (r MySQLRepository) ListComments(ctx context.Context, itemID int64) ([]Comment, error) {
	page, err := r.ListCommentsPage(ctx, itemID, 0)
	if err != nil {
		return nil, err
	}
	return page.Comments, nil
}

// ListCommentsPage returns up to commentListPageSize comments newer-first via before (0 = newest page).
// Comments in the page are ASC for display; nextBefore points at the oldest id on the page when more exist.
func (r MySQLRepository) ListCommentsPage(ctx context.Context, itemID int64, before int64) (CommentPage, error) {
	page := CommentPage{Comments: []Comment{}}
	query := `SELECT id, item_id, author, body, created_by_user_id, created_at, updated_at
 FROM item_comments WHERE item_id=?`
	pid := scopedProjectID(ctx)
	query += childProjectPredicate
	args := []any{itemID, pid, pid}
	if before > 0 {
		var at time.Time
		var id int64
		err := r.DB.QueryRowContext(ctx, `SELECT created_at, id FROM item_comments WHERE id=? AND item_id=?`+childProjectPredicate, before, itemID, pid, pid).Scan(&at, &id)
		if err == sql.ErrNoRows {
			return page, errCommentListBefore
		}
		if err != nil {
			return page, fmt.Errorf("list comments before: %w", err)
		}
		query += " AND (created_at<? OR (created_at=? AND id<?))"
		args = append(args, at, at, id)
	}
	rows, err := r.DB.QueryContext(ctx, query+` ORDER BY created_at DESC, id DESC LIMIT ?`, append(args, commentListFetchLimit)...)
	if err != nil {
		return page, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()
	desc := make([]Comment, 0, commentListPageSize)
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return page, err
		}
		desc = append(desc, c)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	if len(desc) > commentListPageSize {
		desc = desc[:commentListPageSize]
		page.NextBefore = desc[len(desc)-1].ID
	}
	// ASC for callers
	for i, j := 0, len(desc)-1; i < j; i, j = i+1, j-1 {
		desc[i], desc[j] = desc[j], desc[i]
	}
	page.Comments = desc
	return page, nil
}

var errCommentListBefore = errors.New("comment list before invalid")

func (r MySQLRepository) CreateComment(ctx context.Context, itemID int64, author, body string, createdByUserID int64) (Comment, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Comment{}, err
	}
	defer tx.Rollback()
	if err = ensureActiveItemForWrite(ctx, tx, itemID); err != nil {
		return Comment{}, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO item_comments(item_id, author, body, created_by_user_id) VALUES (?,?,?,?)`,
		itemID, author, body, createdByUserID)
	if err != nil {
		return Comment{}, fmt.Errorf("create comment: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Comment{}, err
	}
	comment, err := getCommentFrom(ctx, tx, itemID, id)
	if err != nil {
		return Comment{}, err
	}
	if err = tx.Commit(); err != nil {
		return Comment{}, err
	}
	return comment, nil
}

func (r MySQLRepository) GetComment(ctx context.Context, itemID, commentID int64) (Comment, error) {
	return r.getComment(ctx, itemID, commentID)
}

func (r MySQLRepository) UpdateComment(ctx context.Context, itemID, commentID int64, body *string) (Comment, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return Comment{}, err
	}
	defer tx.Rollback()
	if err = ensureActiveItemForWrite(ctx, tx, itemID); err != nil {
		return Comment{}, err
	}
	cur, err := getCommentFrom(ctx, tx, itemID, commentID)
	if err != nil {
		return Comment{}, err
	}
	nextBody := cur.Body
	if body != nil {
		nextBody = *body
	}
	result, err := tx.ExecContext(ctx, `UPDATE item_comments SET body=? WHERE id=? AND item_id=?`,
		nextBody, commentID, itemID)
	if err != nil {
		return Comment{}, fmt.Errorf("update comment: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Comment{}, err
	}
	if changed == 0 {
		return Comment{}, ErrNotFound
	}
	next, err := getCommentFrom(ctx, tx, itemID, commentID)
	if err != nil {
		return Comment{}, err
	}
	if err = tx.Commit(); err != nil {
		return Comment{}, err
	}
	return next, nil
}

func (r MySQLRepository) DeleteComment(ctx context.Context, itemID, commentID int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ensureActiveItemForWrite(ctx, tx, itemID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM item_comments WHERE id=? AND item_id=?`+childProjectPredicate, commentID, itemID, scopedProjectID(ctx), scopedProjectID(ctx))
	if err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func (r MySQLRepository) getComment(ctx context.Context, itemID, commentID int64) (Comment, error) {
	return getCommentFrom(ctx, r.DB, itemID, commentID)
}

func getCommentFrom(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, itemID, commentID int64) (Comment, error) {
	row := q.QueryRowContext(ctx, `SELECT id, item_id, author, body, created_by_user_id, created_at, updated_at
 FROM item_comments WHERE id=? AND item_id=?`+childProjectPredicate, commentID, itemID, scopedProjectID(ctx), scopedProjectID(ctx))
	c, err := scanComment(row)
	if err == sql.ErrNoRows {
		return Comment{}, ErrNotFound
	}
	if err != nil {
		return Comment{}, fmt.Errorf("get comment: %w", err)
	}
	return c, nil
}

type commentScanner interface {
	Scan(dest ...any) error
}

func scanComment(s commentScanner) (Comment, error) {
	var c Comment
	var createdBy sql.NullInt64
	err := s.Scan(&c.ID, &c.ItemID, &c.Author, &c.Body, &createdBy, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, err
	}
	if createdBy.Valid {
		v := createdBy.Int64
		c.CreatedByUserID = &v
	}
	return c, nil
}
