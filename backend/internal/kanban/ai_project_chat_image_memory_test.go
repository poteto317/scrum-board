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

func (m *memoryRepo) AssertProjectAIChatImagesPending(_ context.Context, projectID, userID int64, ids []int64) error {
	m.ensureProjectAIChatImages()
	for _, id := range ids {
		row, ok := m.projectAIChatImages[id]
		if !ok || row.meta.ProjectID != projectID || row.meta.UserID != userID || row.meta.MessageID != nil {
			return errProjectAIChatImageIDs
		}
	}
	return nil
}

func (m *memoryRepo) linkProjectAIChatImages(projectID, userID, messageID int64, ids []int64) error {
	m.ensureProjectAIChatImages()
	for _, id := range ids {
		row, ok := m.projectAIChatImages[id]
		if !ok || row.meta.ProjectID != projectID || row.meta.UserID != userID || row.meta.MessageID != nil {
			return errProjectAIChatImageIDs
		}
		mid := messageID
		row.meta.MessageID = &mid
		m.projectAIChatImages[id] = row
	}
	return nil
}

func (m *memoryRepo) attachProjectAIChatImages(projectID, userID int64, messages []ProjectAIMessage) {
	m.ensureProjectAIChatImages()
	byMessage := map[int64][]ProjectAIChatImageRef{}
	for id, row := range m.projectAIChatImages {
		if row.meta.ProjectID != projectID || row.meta.UserID != userID || row.meta.MessageID == nil {
			continue
		}
		mid := *row.meta.MessageID
		byMessage[mid] = append(byMessage[mid], ProjectAIChatImageRef{
			ID: id, ContentType: row.meta.ContentType, ContentURL: projectAIChatImageContentPath(projectID, id),
		})
	}
	for i := range messages {
		if list := byMessage[messages[i].ID]; len(list) > 0 {
			messages[i].Images = list
		}
	}
}
