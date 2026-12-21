package kanban

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

func (r MySQLRepository) CountPendingProjectAIChatImages(ctx context.Context, projectID, userID int64) (int, error) {
	if projectID <= 0 || userID <= 0 {
		return 0, nil
	}
	var n int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IS NULL`, projectID, userID).Scan(&n)
	return n, err
}

// projectAIChatImageLockWaitSeconds is how long an upload waits for the lock of its user×project.
const projectAIChatImageLockWaitSeconds = 5

func projectAIChatImageLockName(projectID, userID int64) string {
	return fmt.Sprintf("scrum:aichatimg:%d:%d", userID, projectID)
}

// acquireNamedLock takes the MySQL named lock on conn, waiting up to waitSeconds. It returns the
// func that releases it on the same connection (it also runs when ctx is already cancelled). A
// lock that is not free in time is errProjectAIChatImageBusy.
func acquireNamedLock(ctx context.Context, conn *sql.Conn, name string, waitSeconds int) (func(), error) {
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(?, ?)`, name, waitSeconds).Scan(&got); err != nil {
		return nil, fmt.Errorf("get lock: %w", err)
	}
	if !got.Valid || got.Int64 != 1 {
		return nil, errProjectAIChatImageBusy
	}
	return func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var released sql.NullInt64
		if err := conn.QueryRowContext(releaseCtx, `SELECT RELEASE_LOCK(?)`, name).Scan(&released); err != nil || !released.Valid || released.Int64 != 1 {
			slog.Error("release named lock", "name", name, "error", err)
			// The lock may still be held by this session: a connection returned to the pool
			// would carry it to the next user (and block that user×project until it ends). Mark
			// the connection bad so database/sql closes it (which frees the lock) instead.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}, nil
}

func (r MySQLRepository) CreateProjectAIChatImage(
	ctx context.Context,
	projectID, userID int64,
	contentType string,
	data []byte,
) (ProjectAIChatImage, error) {
	if projectID <= 0 || userID <= 0 || len(data) == 0 || int64(len(data)) > attachmentMaxBytesFor(contentType) {
		return ProjectAIChatImage{}, ErrAttachmentInvalid
	}
	// The limits of the unlinked uploads (count and bytes per user×project) are checked and the
	// row inserted in one transaction, inside a named lock of that user×project: two uploads of
	// one user×project run one after another and cannot both pass the check, while the projects
	// row stays unlocked (a slow BLOB insert would otherwise hold up every write that needs the
	// project's foreign key). The lock lives on one connection, so the transaction uses it too.
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return ProjectAIChatImage{}, err
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, projectAIChatImageLockName(projectID, userID), projectAIChatImageLockWaitSeconds)
	if err != nil {
		return ProjectAIChatImage{}, err
	}
	defer release()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return ProjectAIChatImage{}, err
	}
	defer tx.Rollback()
	var existingProject int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id=?`, projectID).Scan(&existingProject); err != nil {
		return ProjectAIChatImage{}, dbError(err)
	}
	var pendingCount, pendingBytes int64
	if err = tx.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(OCTET_LENGTH(bytes)), 0) FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IS NULL`, projectID, userID).Scan(&pendingCount, &pendingBytes); err != nil {
		return ProjectAIChatImage{}, err
	}
	if err = checkPendingLimits(pendingCount, pendingBytes, int64(len(data))); err != nil {
		return ProjectAIChatImage{}, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO project_ai_chat_images (project_id, user_id, content_type, bytes)
VALUES (?, ?, ?, ?)`, projectID, userID, contentType, data)
	if err != nil {
		return ProjectAIChatImage{}, fmt.Errorf("insert project ai chat image: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ProjectAIChatImage{}, err
	}
	if err = tx.Commit(); err != nil {
		return ProjectAIChatImage{}, err
	}
	return ProjectAIChatImage{
		ID:          id,
		ProjectID:   projectID,
		UserID:      userID,
		ContentType: contentType,
		ByteSize:    int64(len(data)),
		ContentURL:  projectAIChatImageContentPath(projectID, id),
		CreatedAt:   time.Now().UTC(),
	}, nil
}

func (r MySQLRepository) GetProjectAIChatImage(
	ctx context.Context,
	projectID, userID, imageID int64,
) (ProjectAIChatImage, []byte, error) {
	if projectID <= 0 || userID <= 0 || imageID <= 0 {
		return ProjectAIChatImage{}, nil, ErrNotFound
	}
	var img ProjectAIChatImage
	var data []byte
	var messageID sql.NullInt64
	err := r.DB.QueryRowContext(ctx, `
SELECT id, project_id, user_id, content_type, bytes, message_id, created_at
FROM project_ai_chat_images
WHERE id = ? AND project_id = ? AND user_id = ?`, imageID, projectID, userID).Scan(
		&img.ID, &img.ProjectID, &img.UserID, &img.ContentType, &data, &messageID, &img.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectAIChatImage{}, nil, ErrNotFound
	}
	if err != nil {
		return ProjectAIChatImage{}, nil, err
	}
	if messageID.Valid {
		id := messageID.Int64
		img.MessageID = &id
	}
	img.ByteSize = int64(len(data))
	img.ContentURL = projectAIChatImageContentPath(projectID, img.ID)
	return img, data, nil
}

// GetProjectAIChatImageMeta reads the row without selecting bytes (see Repository).
func (r MySQLRepository) GetProjectAIChatImageMeta(
	ctx context.Context,
	projectID, userID, imageID int64,
) (ProjectAIChatImageMeta, error) {
	if projectID <= 0 || userID <= 0 || imageID <= 0 {
		return ProjectAIChatImageMeta{}, ErrNotFound
	}
	var meta ProjectAIChatImageMeta
	var messageID sql.NullInt64
	err := r.DB.QueryRowContext(ctx, `
SELECT id, project_id, user_id, content_type, message_id, created_at
FROM project_ai_chat_images
WHERE id = ? AND project_id = ? AND user_id = ?`, imageID, projectID, userID).Scan(
		&meta.ID, &meta.ProjectID, &meta.UserID, &meta.ContentType, &messageID, &meta.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectAIChatImageMeta{}, ErrNotFound
	}
	if err != nil {
		return ProjectAIChatImageMeta{}, err
	}
	if messageID.Valid {
		id := messageID.Int64
		meta.MessageID = &id
	}
	return meta, nil
}

// AssertProjectAIChatImagesPending ensures every id is a pending image of this project×user.
func (r MySQLRepository) AssertProjectAIChatImagesPending(ctx context.Context, projectID, userID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+2)
	args = append(args, projectID, userID)
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	q := fmt.Sprintf(`SELECT COUNT(*) FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IS NULL AND id IN (%s)`, strings.Join(placeholders, ","))
	var n int
	if err := r.DB.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return err
	}
	if n != len(ids) {
		return errProjectAIChatImageIDs
	}
	return nil
}

// ListProjectAIChatImagesByMessageIDs loads bytes for linked images of the given messages. A
// video comes back as a marker without bytes (its bytes are not selected: MySQL does not read
// the blob of a row the CASE skips), since a video is never given to the model.
func (r MySQLRepository) ListProjectAIChatImagesByMessageIDs(
	ctx context.Context,
	projectID, userID int64,
	messageIDs []int64,
) (map[int64][]ChatImage, error) {
	out := map[int64][]ChatImage{}
	if len(messageIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(messageIDs))
	args := make([]any, 0, len(messageIDs)+2)
	args = append(args, projectID, userID)
	for i, id := range messageIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	q := fmt.Sprintf(`SELECT message_id, content_type,
  CASE WHEN content_type LIKE 'video/%%' THEN NULL ELSE bytes END
FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IN (%s) ORDER BY id`, strings.Join(placeholders, ","))
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list project ai chat image bytes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var messageID int64
		var contentType string
		var data []byte
		if err := rows.Scan(&messageID, &contentType, &data); err != nil {
			return nil, err
		}
		out[messageID] = append(out[messageID], ChatImage{MediaType: contentType, Data: data})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func listProjectAIChatImageIDsByMessageTx(ctx context.Context, tx *sql.Tx, projectID, userID, messageID int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id=? ORDER BY id`, projectID, userID, messageID)
	if err != nil {
		return nil, fmt.Errorf("list project ai chat image ids: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func linkProjectAIChatImagesTx(ctx context.Context, tx *sql.Tx, projectID, userID, messageID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, `
UPDATE project_ai_chat_images SET message_id=?
WHERE id=? AND project_id=? AND user_id=? AND message_id IS NULL`, messageID, id, projectID, userID)
		if err != nil {
			return fmt.Errorf("link project ai chat image: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return errProjectAIChatImageIDs
		}
	}
	return nil
}

func (r MySQLRepository) attachProjectAIChatImages(ctx context.Context, projectID, userID int64, messages []ProjectAIMessage) error {
	if len(messages) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(messages))
	for _, m := range messages {
		if m.Role == AIRoleUser {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+2)
	args = append(args, projectID, userID)
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	q := fmt.Sprintf(`SELECT id, message_id, content_type FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IN (%s) ORDER BY id`, strings.Join(placeholders, ","))
	rows, err := r.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("list project ai chat images: %w", err)
	}
	defer rows.Close()
	byMessage := map[int64][]ProjectAIChatImageRef{}
	for rows.Next() {
		var id, messageID int64
		var contentType string
		if err := rows.Scan(&id, &messageID, &contentType); err != nil {
			return err
		}
		byMessage[messageID] = append(byMessage[messageID], ProjectAIChatImageRef{
			ID: id, ContentType: contentType, ContentURL: projectAIChatImageContentPath(projectID, id),
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range messages {
		if list := byMessage[messages[i].ID]; len(list) > 0 {
			messages[i].Images = list
		}
	}
	return nil
}

// PurgeExpiredPendingProjectAIChatImages deletes unlinked images at or before cutoff.
func (r MySQLRepository) PurgeExpiredPendingProjectAIChatImages(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := r.DB.ExecContext(ctx, `
DELETE FROM project_ai_chat_images
WHERE message_id IS NULL AND created_at <= ?`, cutoff.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
