package kanban

import "time"

// boardResponseBody is the GET /api/board payload. Items drop empty preview-only
// fields without changing the shared Item JSON tags used by detail/archive.
// GET /api/backlog reuses listPreviewItemDTOs (omissions live on boardItemDTO tags).
type boardResponseBody struct {
	Columns  []Column       `json:"columns"`
	Items    []boardItemDTO `json:"items"`
	Settings BoardSettings  `json:"settings"`
}

// boardItemDTO is the list-preview wire shape for board / backlog / backlog order.
// No solution field (always omitted). Empty closeReason / prUrls / prTitles /
// relatedItems are omitted via omitempty. Shared Item tags stay unchanged (L-1600).
type boardItemDTO struct {
	Number          int64         `json:"number"`
	ID              int64         `json:"id"`
	ColumnID        int64         `json:"columnId"`
	ProjectID       int64         `json:"projectId"`
	Title           string        `json:"title"`
	Description     string        `json:"description"`
	Position        int           `json:"position"`
	OffsetY         int           `json:"offsetY"`
	BacklogPosition int           `json:"backlogPosition"`
	PRURLs          []string      `json:"prUrls,omitempty"`
	PRTitles        []string      `json:"prTitles,omitempty"`
	RelatedItems    []RelatedItem `json:"relatedItems,omitempty"`
	Labels          []Label       `json:"labels"`
	Assignee        string        `json:"assignee"`
	CloseReason     string        `json:"closeReason,omitempty"`
	Favorite        bool          `json:"favorite"`
	DueAt           *time.Time    `json:"dueAt"`
	DoneAt          *time.Time    `json:"doneAt,omitempty"`
	ArchivedAt      *time.Time    `json:"archivedAt,omitempty"`
	DeletedAt       *time.Time    `json:"deletedAt,omitempty"`
	ViewAccess      string        `json:"viewAccess"`
	EditAccess      string        `json:"editAccess"`
	CreatedByUserID *int64        `json:"createdByUserId"`
	ViewerCanEdit   bool          `json:"canEdit,omitempty"`
	ViewerCanManage bool          `json:"canManage,omitempty"`
	ACL             *ItemACL      `json:"acl,omitempty"`
	CreatedAt       time.Time     `json:"createdAt"`
	UpdatedAt       time.Time     `json:"updatedAt"`
}

func boardResponse(b Board) boardResponseBody {
	return boardResponseBody{Columns: b.Columns, Items: listPreviewItemDTOs(b.Items), Settings: b.Settings}
}

// listPreviewItemDTOs maps items to board list-preview DTOs (board GET, backlog GET, backlog PUT order).
func listPreviewItemDTOs(items []Item) []boardItemDTO {
	out := make([]boardItemDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toBoardItemDTO(it))
	}
	return out
}

func toBoardItemDTO(it Item) boardItemDTO {
	return boardItemDTO{
		Number:          it.Number,
		ID:              it.ID,
		ColumnID:        it.ColumnID,
		ProjectID:       it.ProjectID,
		Title:           it.Title,
		Description:     it.Description,
		Position:        it.Position,
		OffsetY:         it.OffsetY,
		BacklogPosition: it.BacklogPosition,
		PRURLs:          it.PRURLs,
		PRTitles:        it.PRTitles,
		RelatedItems:    it.RelatedItems,
		Labels:          it.Labels,
		Assignee:        it.Assignee,
		CloseReason:     it.CloseReason,
		Favorite:        it.Favorite,
		DueAt:           it.DueAt,
		DoneAt:          it.DoneAt,
		ArchivedAt:      it.ArchivedAt,
		DeletedAt:       it.DeletedAt,
		ViewAccess:      it.ViewAccess,
		EditAccess:      it.EditAccess,
		CreatedByUserID: it.CreatedByUserID,
		ViewerCanEdit:   it.ViewerCanEdit,
		ViewerCanManage: it.ViewerCanManage,
		ACL:             it.ACL,
		CreatedAt:       it.CreatedAt,
		UpdatedAt:       it.UpdatedAt,
	}
}

func scopeBoardColumns(b *Board, pid int64) {
	b.Settings.ActiveProjectID = pid
	b.Columns = visibleColumns(b.Columns, pid)
	for i := range b.Columns {
		if len(b.Columns[i].ProjectIDs) > 0 {
			b.Columns[i].ProjectIDs = []int64{pid}
		}
	}
	if validateColumnProject(b.Columns, b.Settings.MobileBoardColumnID, pid) != nil {
		b.Settings.MobileBoardColumnID = 0
		if len(b.Columns) > 0 {
			b.Settings.MobileBoardColumnID = b.Columns[0].ID
		}
	}
}
