package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (r MySQLRepository) CreateProjectAIChatImage(
	ctx context.Context,
	projectID, userID int64,
	contentType string,
	data []byte,
) (ProjectAIChatImage, error) {
	if projectID <= 0 || userID <= 0 || len(data) == 0 || len(data) > int(projectAIChatImageMaxBytes) {
		return ProjectAIChatImage{}, ErrAttachmentInvalid
	}
	res, err := r.DB.ExecContext(ctx, `
INSERT INTO project_ai_chat_images (project_id, user_id, content_type, bytes)
VALUES (?, ?, ?, ?)`, projectID, userID, contentType, data)
	if err != nil {
		return ProjectAIChatImage{}, fmt.Errorf("insert project ai chat image: %w", err)
	}
	id, err := res.LastInsertId()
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
