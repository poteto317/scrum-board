package kanban

import (
	"context"
	"sort"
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

func (m *memoryRepo) CountPendingProjectAIChatImages(_ context.Context, projectID, userID int64) (int, error) {
	m.ensureProjectAIChatImages()
	n := 0
	for _, row := range m.projectAIChatImages {
		if row.meta.ProjectID == projectID && row.meta.UserID == userID && row.meta.MessageID == nil {
			n++
		}
	}
	return n, nil
}

func (m *memoryRepo) CreateProjectAIChatImage(
	ctx context.Context,
	projectID, userID int64,
	contentType string,
	data []byte,
) (ProjectAIChatImage, error) {
	m.ensureProjectAIChatImages()
	if projectID <= 0 || userID <= 0 || len(data) == 0 || int64(len(data)) > attachmentMaxBytesFor(contentType) {
		return ProjectAIChatImage{}, ErrAttachmentInvalid
	}
	m.dropExpiredChatImages(userID, nil)
	var pendingCount int
	var pendingBytes int64
	for _, row := range m.projectAIChatImages {
		if row.meta.ProjectID == projectID && row.meta.UserID == userID && row.meta.MessageID == nil {
			pendingCount++
			pendingBytes += int64(len(row.data))
		}
	}
	if err := checkPendingLimits(int64(pendingCount), pendingBytes, int64(len(data))); err != nil {
		return ProjectAIChatImage{}, err
	}
	if err := m.checkUserAttachmentRoom(ctx, projectID, userID, int64(len(data))); err != nil {
		return ProjectAIChatImage{}, err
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

func (m *memoryRepo) GetProjectAIChatImageMeta(
	_ context.Context,
	projectID, userID, imageID int64,
) (ProjectAIChatImageMeta, error) {
	m.ensureProjectAIChatImages()
	row, ok := m.projectAIChatImages[imageID]
	if !ok || row.meta.ProjectID != projectID || row.meta.UserID != userID {
		return ProjectAIChatImageMeta{}, ErrNotFound
	}
	return ProjectAIChatImageMeta{
		ID: row.meta.ID, ProjectID: row.meta.ProjectID, UserID: row.meta.UserID,
		ContentType: row.meta.ContentType, MessageID: row.meta.MessageID, CreatedAt: row.meta.CreatedAt,
	}, nil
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

func (m *memoryRepo) ListProjectAIChatImagesByMessageIDs(
	_ context.Context,
	projectID, userID int64,
	messageIDs []int64,
) (map[int64][]ChatImage, error) {
	m.ensureProjectAIChatImages()
	out := map[int64][]ChatImage{}
	want := map[int64]struct{}{}
	for _, id := range messageIDs {
		want[id] = struct{}{}
	}
	ids := make([]int64, 0, len(m.projectAIChatImages))
	for id := range m.projectAIChatImages {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		row := m.projectAIChatImages[id]
		if row.meta.ProjectID != projectID || row.meta.UserID != userID || row.meta.MessageID == nil {
			continue
		}
		if _, ok := want[*row.meta.MessageID]; !ok {
			continue
		}
		mid := *row.meta.MessageID
		if isVideoAttachmentMIME(row.meta.ContentType) {
			out[mid] = append(out[mid], ChatImage{MediaType: row.meta.ContentType})
			continue
		}
		out[mid] = append(out[mid], ChatImage{MediaType: row.meta.ContentType, Data: append([]byte(nil), row.data...)})
	}
	return out, nil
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

func (m *memoryRepo) PurgeExpiredPendingProjectAIChatImages(_ context.Context, cutoff time.Time) (int64, error) {
	m.ensureProjectAIChatImages()
	cutoff = cutoff.UTC()
	var n int64
	for id, row := range m.projectAIChatImages {
		if row.meta.MessageID != nil {
			continue
		}
		if !row.meta.CreatedAt.After(cutoff) {
			delete(m.projectAIChatImages, id)
			n++
		}
	}
	return n, nil
}
