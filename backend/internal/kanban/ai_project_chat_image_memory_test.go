package kanban

import (
	"context"
	"time"
)

type memoryProjectAIChatImage struct {
	meta ProjectAIChatImage
	data []byte
}

func (m *memoryRepo) ensureProjectAIChatImages() {
	if m.projectAIChatImages == nil {
		m.projectAIChatImages = map[int64]memoryProjectAIChatImage{}
	}
}

func (m *memoryRepo) CreateProjectAIChatImage(
	_ context.Context,
	projectID, userID int64,
	contentType string,
	data []byte,
) (ProjectAIChatImage, error) {
	m.ensureProjectAIChatImages()
	if projectID <= 0 || userID <= 0 || len(data) == 0 || len(data) > int(projectAIChatImageMaxBytes) {
		return ProjectAIChatImage{}, ErrAttachmentInvalid
	}
	m.nextProjectAIChatImageID++
	id := m.nextProjectAIChatImageID
	img := ProjectAIChatImage{
		ID:          id,
		ProjectID:   projectID,
		UserID:      userID,
		ContentType: contentType,
		ByteSize:    int64(len(data)),
		ContentURL:  projectAIChatImageContentPath(projectID, id),
		CreatedAt:   time.Now().UTC(),
	}
	m.projectAIChatImages[id] = memoryProjectAIChatImage{meta: img, data: append([]byte(nil), data...)}
	return img, nil
}

func (m *memoryRepo) GetProjectAIChatImage(
	_ context.Context,
	projectID, userID, imageID int64,
) (ProjectAIChatImage, []byte, error) {
	m.ensureProjectAIChatImages()
	row, ok := m.projectAIChatImages[imageID]
	if !ok || row.meta.ProjectID != projectID || row.meta.UserID != userID {
		return ProjectAIChatImage{}, nil, ErrNotFound
	}
	out := row.meta
	out.ContentURL = projectAIChatImageContentPath(projectID, imageID)
	return out, append([]byte(nil), row.data...), nil
}
