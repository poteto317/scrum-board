package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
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

// CreateProjectAIChatImage checks the limits and stores the image, unsent. userID must be the user of ctx:
// the role comes from ctx, the usage from userID.
func (r MySQLRepository) CreateProjectAIChatImage(
	ctx context.Context,
	projectID, userID int64,
	contentType string,
	data []byte,
) (ProjectAIChatImage, error) {
	if projectID <= 0 || userID <= 0 || len(data) == 0 || int64(len(data)) > attachmentMaxBytesFor(contentType) {
		return ProjectAIChatImage{}, ErrAttachmentInvalid
	}
	// The limits are checked and the row inserted while no other upload of the user runs, so two uploads
	// cannot both pass. The projects row stays unlocked: a slow BLOB insert would otherwise hold up every
	// write that needs the project's foreign key.
	var id int64
	err := withUserAttachmentsTx(ctx, r.DB, userID, func(tx *sql.Tx) (err error) {
		id, err = insertProjectAIChatImage(ctx, tx, projectID, userID, contentType, data)
		return err
	})
	if err != nil {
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

// insertProjectAIChatImage runs in withUserAttachmentsTx.
func insertProjectAIChatImage(ctx context.Context, tx *sql.Tx, projectID, userID int64, contentType string, data []byte) (int64, error) {
	size := int64(len(data))
	var existingProject int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id=?`, projectID).Scan(&existingProject); err != nil {
		return 0, dbError(err)
	}
	if err := deleteExpiredPendingImagesOfUser(ctx, tx, userID, expiredPendingCutoff(time.Now()), nil); err != nil {
		return 0, err
	}
	if err := fillChatImageSizesOfUser(ctx, tx, userID); err != nil {
		return 0, err
	}
	var pendingCount, pendingBytes int64
	if err := tx.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(byte_size), 0) FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IS NULL`, projectID, userID).Scan(&pendingCount, &pendingBytes); err != nil {
		return 0, err
	}
	if err := checkPendingLimits(pendingCount, pendingBytes, size); err != nil {
		return 0, err
	}
	if err := checkUserAttachmentRoom(ctx, tx, projectID, userID, size); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO project_ai_chat_images (project_id, user_id, content_type, bytes, byte_size)
VALUES (?, ?, ?, ?, ?)`, projectID, userID, contentType, data, size)
	if err != nil {
		return 0, fmt.Errorf("insert project ai chat image: %w", err)
	}
	return res.LastInsertId()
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
	img.MessageID = nullInt64Ptr(messageID)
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
	meta.MessageID = nullInt64Ptr(messageID)
	return meta, nil
}

// AssertProjectAIChatImagesPending ensures every id is a pending image of this project×user.
func (r MySQLRepository) AssertProjectAIChatImagesPending(ctx context.Context, projectID, userID int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := append([]any{projectID, userID}, int64Args(ids)...)
	q := fmt.Sprintf(`SELECT COUNT(*) FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IS NULL AND id IN (%s)`, placeholders(len(ids)))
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
	args := append([]any{projectID, userID}, int64Args(messageIDs)...)
	q := fmt.Sprintf(`SELECT message_id, content_type,
  CASE WHEN content_type LIKE 'video/%%' THEN NULL ELSE bytes END
FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IN (%s) ORDER BY id`, placeholders(len(messageIDs)))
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
	args := append([]any{projectID, userID}, int64Args(ids)...)
	q := fmt.Sprintf(`SELECT id, message_id, content_type FROM project_ai_chat_images
WHERE project_id=? AND user_id=? AND message_id IN (%s) ORDER BY id`, placeholders(len(ids)))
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

// fillChatImageSizesOfUser fills in the sizes that a server without byte_size left out.
func fillChatImageSizesOfUser(ctx context.Context, tx *sql.Tx, userID int64) error {
	unsized, err := queryIDs(ctx, tx, `SELECT id FROM project_ai_chat_images WHERE user_id = ? AND byte_size = 0`, userID)
	if err != nil {
		return err
	}
	return fillChatImageSizes(ctx, tx, unsized)
}

// deleteExpiredPendingImagesOfUser is PurgeExpiredPendingProjectAIChatImages for one user: nobody can delete
// these images on screen, and the purge job may be missing. It leaves the images in keep.
func deleteExpiredPendingImagesOfUser(ctx context.Context, tx *sql.Tx, userID int64, cutoff time.Time, keep []int64) error {
	// By id: a DELETE by user would lock the gaps where other people insert.
	ids, err := queryIDs(ctx, tx, `SELECT id FROM project_ai_chat_images WHERE user_id = ? AND `+expiredPendingSQL, userID, cutoff)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if slices.Contains(keep, id) {
			continue
		}
		// The condition again: the image may have been sent meanwhile.
		if _, err := tx.ExecContext(ctx, `DELETE FROM project_ai_chat_images WHERE id = ? AND `+expiredPendingSQL, id, cutoff); err != nil {
			return fmt.Errorf("delete expired chat image %d: %w", id, err)
		}
	}
	return nil
}

// fillChatImageSizes writes byte_size one row at a time, by id: one UPDATE of them all would lock every row
// it reads.
func fillChatImageSizes(ctx context.Context, q dbQuerier, ids []int64) error {
	for _, id := range ids {
		var size int64
		err := q.QueryRowContext(ctx, `SELECT OCTET_LENGTH(bytes) FROM project_ai_chat_images WHERE id = ?`, id).Scan(&size)
		if errors.Is(err, sql.ErrNoRows) {
			continue // deleted meanwhile
		}
		if err == nil {
			_, err = q.ExecContext(ctx, `UPDATE project_ai_chat_images SET byte_size = ? WHERE id = ?`, size, id)
		}
		if err != nil {
			return fmt.Errorf("size of chat image %d: %w", id, err)
		}
	}
	return nil
}

// expiredPendingSQL is the condition of an unsent image that has expired; its argument is the cutoff.
const expiredPendingSQL = `message_id IS NULL AND created_at <= ?`

func expiredPendingCutoff(now time.Time) time.Time {
	return now.UTC().Add(-projectAIChatImagePendingTTL)
}

// PurgeExpiredPendingProjectAIChatImages deletes unlinked images at or before cutoff.
func (r MySQLRepository) PurgeExpiredPendingProjectAIChatImages(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM project_ai_chat_images WHERE `+expiredPendingSQL, cutoff.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
