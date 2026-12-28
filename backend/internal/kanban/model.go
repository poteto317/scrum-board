package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
)

var (
	ErrNotFound             = errors.New("not found")
	ErrColumn               = errors.New("unknown column")
	ErrDuplicate            = errors.New("duplicate column")
	ErrColumnOrder          = errors.New("invalid column order")
	ErrColumnMismatch       = errors.New("column set mismatch")
	ErrItemOrder            = errors.New("invalid item order")
	ErrItemOrderMismatch    = errors.New("item set mismatch")
	ErrBacklogOrder         = errors.New("invalid backlog order")
	ErrBacklogMismatch      = errors.New("backlog set mismatch")
	ErrBoardSettings        = errors.New("invalid board settings")
	ErrProject              = errors.New("invalid project")
	ErrProjectPlatforms     = errors.New("invalid project platforms")
	ErrProjectConflict      = errors.New("project conflict")
	ErrProjectLimit         = errors.New("project limit")
	ErrProjectOrder         = errors.New("invalid project order")
	ErrProjectMismatch      = errors.New("project set mismatch")
	ErrItemTemplateOrder    = errors.New("invalid item template order")
	ErrItemTemplateMismatch = errors.New("item template set mismatch")
	ErrRoadmapVerify        = errors.New("roadmap verify not ready")
	ErrRoadmapItem          = errors.New("roadmap item invalid")
	ErrRoadmapParent        = errors.New("roadmap parent invalid")
	ErrRoadmapEdge          = errors.New("roadmap edge invalid")
	ErrSprint               = errors.New("invalid sprint")
	ErrSprintConflict       = errors.New("sprint conflict")
	ErrRecurring            = errors.New("invalid recurring rule")
)

const (
	CardLayoutPack = "pack"
	CardLayoutFree = "free"
	// MaxOffsetY is the inclusive upper bound for free-layout offsetY / offsetYs (CSS px).
	// Values above this are rejected with HTTP 400 on PUT /api/items/order.
	MaxOffsetY = 100_000
	// freePlacementStepY is the approximate vertical gap used when placing a new/moved
	// card at the bottom of a free-layout column (server has no DOM heights).
	freePlacementStepY = 160
)

type Column struct {
	ProjectID int64 `json:"-"`
	// ProjectIDs is always [ProjectID]. It is for screens that were opened before a column belonged
	// to one project: they show a column without it everywhere.
	ProjectIDs []int64 `json:"projectIds"`
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Position   int     `json:"position"`
}
type Project struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Position      int       `json:"position"`
	RoadmapView   string    `json:"roadmapView"`
	RoadmapEdit   string    `json:"roadmapEdit"`
	RepositoryURL *string   `json:"repositoryUrl"` // nil → JSON null（omitempty 禁止）
	Platforms     []string  `json:"platforms"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	// CanManage is filled by projectFor for the creator and admins.
	CanManage bool `json:"canManage"`
	// CreatedByUserID is nil for a project from before creators were recorded.
	CreatedByUserID *int64 `json:"-"`
}
type Item struct {
	Number          int64         `json:"number"`
	ID              int64         `json:"id"`
	ColumnID        int64         `json:"columnId"`
	ProjectID       int64         `json:"projectId"`
	Title           string        `json:"title"`
	Description     string        `json:"description"`
	Solution        string        `json:"solution"`
	Position        int           `json:"position"`
	OffsetY         int           `json:"offsetY"`
	BacklogPosition int           `json:"backlogPosition"`
	PRURLs          []string      `json:"prUrls"`
	PRTitles        []string      `json:"prTitles"`
	RelatedItems    []RelatedItem `json:"relatedItems"`
	Labels          []Label       `json:"labels"`
	Assignee        string        `json:"assignee"`
	CloseReason     string        `json:"closeReason"`
	Favorite        bool          `json:"favorite"`
	DueAt           *time.Time    `json:"dueAt"`
	DoneAt          *time.Time    `json:"doneAt,omitempty"`
	ArchivedAt      *time.Time    `json:"archivedAt,omitempty"`
	DeletedAt       *time.Time    `json:"deletedAt,omitempty"`
	ViewAccess      string        `json:"viewAccess"`
	EditAccess      string        `json:"editAccess"`
	CreatedByUserID *int64        `json:"createdByUserId"`
	// ViewerCanEdit / ViewerCanManage are for the request user (FE form guard). Set on detail replies; omitempty hides false on lists.
	ViewerCanEdit   bool `json:"canEdit,omitempty"`
	ViewerCanManage bool `json:"canManage,omitempty"`
	// ACL is omitempty: only set for manage-capable responses.
	ACL       *ItemACL  `json:"acl,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TrashItem is one soft-deleted card for the trash list API.
type TrashItem struct {
	ID        int64     `json:"id"`
	Number    int64     `json:"number"`
	Title     string    `json:"title"`
	ProjectID int64     `json:"projectId"`
	DeletedAt time.Time `json:"deletedAt"`
}

// TrashEntry is a trash row with the access policy needed to decide who may see it, so the
// list can be filtered without loading each item again.
type TrashEntry struct {
	TrashItem
	ACL ItemACLState
}

type ItemColumnOrder struct {
	ColumnID int64   `json:"columnId"`
	ItemIDs  []int64 `json:"itemIds"`
	OffsetYs *[]int  `json:"offsetYs,omitempty"`
}
type BoardSettings struct {
	CardLayout          string `json:"cardLayout"`
	MobileBoardColumnID int64  `json:"mobileBoardColumnId"`
	ActiveProjectID     int64  `json:"activeProjectId"`
	PasswordMaxAgeDays  int    `json:"passwordMaxAgeDays"`
}
type Board struct {
	Columns  []Column      `json:"columns"`
	Items    []Item        `json:"items"`
	Settings BoardSettings `json:"settings"`
}

// BoardMeta is Board without items: columns and resolved settings only (GET /api/board/meta).
type BoardMeta struct {
	Columns  []Column      `json:"columns"`
	Settings BoardSettings `json:"settings"`
}
type ItemInput struct {
	ColumnID     int64         `json:"columnId"`
	ProjectID    *int64        `json:"projectId,omitempty"`
	Title        string        `json:"title"`
	Description  string        `json:"description"`
	Solution     string        `json:"solution"`
	PRURLs       []string      `json:"prUrls"`
	RelatedItems []RelatedItem `json:"relatedItems"`
	Assignee     string        `json:"assignee"`
	CloseReason  string        `json:"closeReason"`
	Favorite     bool          `json:"favorite"`
	// TemplateIDRaw is templateId as sent; omit = none, null/invalid = 400, else apply before create.
	TemplateIDRaw json.RawMessage `json:"templateId"`
	// LabelIDsRaw is the labelIds key as sent; the handler validates it into LabelIDs.
	LabelIDsRaw json.RawMessage `json:"labelIds"`
	LabelIDs    []int64         `json:"-"`
	// CreatedByUserID is set by the handler from the session; never from JSON.
	CreatedByUserID *int64 `json:"-"`
}
type ItemPatch struct {
	ColumnID     *int64         `json:"columnId"`
	ProjectID    *int64         `json:"projectId,omitempty"`
	Title        *string        `json:"title"`
	Description  *string        `json:"description"`
	Solution     *string        `json:"solution"`
	PRURLs       *[]string      `json:"prUrls"`
	RelatedItems *[]RelatedItem `json:"relatedItems"`
	Assignee     *string        `json:"assignee"`
	CloseReason  *string        `json:"closeReason"`
	Favorite     *bool          `json:"favorite"`
	DueAt        *time.Time     `json:"dueAt"`
	ClearDueAt   bool           `json:"-"`
	// LabelIDs nil = unchanged; empty = remove every label (validated by the handler).
	LabelIDs *[]int64 `json:"-"`
	// ACL fields on general PATCH are rejected by the handler (dedicated /acl API).
	ViewAccess      *string  `json:"viewAccess"`
	EditAccess      *string  `json:"editAccess"`
	ViewUserIDs     *[]int64 `json:"viewUserIds"`
	EditUserIDs     *[]int64 `json:"editUserIds"`
	ACL             *ItemACL `json:"acl"`
	CreatedByUserID *int64   `json:"createdByUserId"`
}

type SprintStatus string

const (
	SprintStatusPlanned   SprintStatus = "planned"
	SprintStatusActive    SprintStatus = "active"
	SprintStatusCompleted SprintStatus = "completed"
)

// Sprint is the API shape for sprint detail (and list when Items/SuggestedVelocity may be zeroed).
type Sprint struct {
	ID                int64        `json:"id"`
	ProjectID         int64        `json:"projectId"`
	Name              string       `json:"name"`
	Goal              string       `json:"goal"`
	StartDate         string       `json:"startDate"` // YYYY-MM-DD
	EndDate           *string      `json:"endDate"`   // YYYY-MM-DD or null
	Status            SprintStatus `json:"status"`
	Velocity          *int         `json:"velocity"`
	SuggestedVelocity int          `json:"suggestedVelocity,omitempty"`
	ItemCount         int          `json:"itemCount"`
	Items             []SprintItem `json:"items,omitempty"`
	CreatedAt         time.Time    `json:"createdAt"`
	UpdatedAt         time.Time    `json:"updatedAt"`
}

type SprintItem struct {
	ID       int64  `json:"id"`
	Number   int64  `json:"number"`
	Title    string `json:"title"`
	ColumnID int64  `json:"columnId"`
	// What deciding who may see the member takes, never serialised. Use only a SprintItem read with
	// sprintMemberColumns: without ProjectID nobody may see it, and without the others it reads as
	// "no restriction".
	ProjectID       int64  `json:"-"`
	ViewAccess      string `json:"-"`
	EditAccess      string `json:"-"`
	CreatedByUserID *int64 `json:"-"`
}

type SprintCreateInput struct {
	Name      string
	Goal      string
	StartDate string
	EndDate   string // required when Weekly is false
	Weekly    bool
	ProjectID int64
}

// SprintWeeklyRule is the project-level weekly sprint creation rule (at most one enabled per project).
type SprintWeeklyRule struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId"`
	Name      string    `json:"name"`
	Goal      string    `json:"goal"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// SprintPatch uses Velocity + ClearVelocity like ItemPatch.DueAt (L-002). Never **int.
type SprintPatch struct {
	Name          *string
	Goal          *string
	StartDate     *string
	EndDate       *string
	Velocity      *int
	ClearVelocity bool
}

// Repository keeps HTTP independent of MySQL, so handlers can be tested without a database.
type Repository interface {
	Board(context.Context) (Board, error)
	// BoardMeta returns the same columns and resolved settings as Board, without reading items.
	BoardMeta(context.Context) (BoardMeta, error)
	// BoardMetaForProject is BoardMeta with the columns of one project; the active project stays the stored one.
	BoardMetaForProject(context.Context, int64) (BoardMeta, error)
	// ActiveProjectID returns the resolved active project id (same rule as Board's
	// settings.activeProjectId) reading only settings, the user's own choice and projects, not columns or items.
	ActiveProjectID(context.Context) (int64, error)
	// CountVisibleStatuses counts accessible Todo, Doing and Review items across all projects.
	CountVisibleStatuses(context.Context, ItemSearchViewer) (StatusCounts, error)
	// Columns returns the ordered columns of every project the caller may use, without reading settings or items.
	Columns(context.Context) ([]Column, error)
	// BoardForProject is Board for projectID instead of the active project, which stays as it is in
	// the settings. projectID must exist; otherwise ErrProject.
	BoardForProject(context.Context, int64) (Board, error)
	ListProjects(context.Context) ([]Project, error)
	// ProjectExists is a one-row check (no full project list). Used by attachment content.
	ProjectExists(ctx context.Context, id int64) (bool, error)
	CreateProject(context.Context, string) (Project, error)
	GetProject(context.Context, int64) (Project, error)
	// GetProjectDrawMyMapEmbedURL returns nil when the column is unset (SQL NULL).
	GetProjectDrawMyMapEmbedURL(context.Context, int64) (*string, error)
	PatchProject(context.Context, int64, ProjectPatch) (Project, error)
	UpdateProject(context.Context, int64, string) (Project, error)
	DeleteProject(context.Context, int64) error
	// ListHiddenProjectIDs returns the projects the user of ctx took out of the project menu, by id.
	// It may name projects the user can no longer use.
	ListHiddenProjectIDs(context.Context) ([]int64, error)
	// SetProjectHidden: ErrNotFound when the user of ctx cannot use the project.
	SetProjectHidden(ctx context.Context, projectID int64, hidden bool) error
	// GetProjectTechDoc: ErrNotFound when the caller cannot use the project.
	GetProjectTechDoc(ctx context.Context, projectID int64) (ProjectTechDoc, error)
	// PutProjectTechDoc returns the saved document. When d.Version is not the stored version it
	// changes nothing, and returns the stored document with ErrTechDocConflict.
	PutProjectTechDoc(ctx context.Context, projectID int64, d ProjectTechDoc) (ProjectTechDoc, error)
	// ListProjectMembers lists the members by id. The caller must have checked access to the project.
	ListProjectMembers(ctx context.Context, projectID int64) ([]User, error)
	// AddProjectMember: ErrNotFound when the project or the user is gone. added is false when the
	// user already was a member. Like RemoveProjectMember it deletes the invitations of the user.
	// The caller must have checked that the actor may manage the project.
	AddProjectMember(ctx context.Context, projectID, userID int64) (added bool, err error)
	// RemoveProjectMember: ErrNotFound when userID is not a member. The caller must have checked that
	// the actor may manage the project or is the member leaving it.
	RemoveProjectMember(ctx context.Context, projectID, userID int64) error
	// InviteToProject invites whoever has loginName, and returns the invitation the project already has for
	// that name when there is one (created is false). It returns ErrNotFound without the project,
	// ErrAlreadyMember or ErrInvitationLimit, but never tells the caller that nobody has the name. The caller must have checked that inviterID may manage
	// the project.
	InviteToProject(ctx context.Context, projectID, inviterID int64, loginName string, now time.Time) (inv ProjectInvitation, created bool, err error)
	// ListProjectInvitations lists the invitations of the project that have not run out, by id, with the
	// declined ones. The caller must have checked that the actor may manage the project.
	ListProjectInvitations(ctx context.Context, projectID int64, now time.Time) ([]ProjectInvitation, error)
	// CancelProjectInvitation: ErrNotFound when the project has no such invitation. The caller must have
	// checked that the actor may manage the project.
	CancelProjectInvitation(ctx context.Context, projectID, id int64) error
	// ListReceivedInvitations lists the invitations userID can answer, by id.
	ListReceivedInvitations(ctx context.Context, userID int64, now time.Time) ([]ReceivedInvitation, error)
	// AcceptInvitation makes userID a member, DeclineInvitation hides the invitation from them. Both return
	// the project, or ErrNotFound for an invitation userID cannot answer.
	AcceptInvitation(ctx context.Context, id, userID int64, now time.Time) (projectID int64, err error)
	DeclineInvitation(ctx context.Context, id, userID int64, now time.Time) (projectID int64, err error)
	// ListCoMembers lists the users who share a project with userID, without userID, by id.
	ListCoMembers(ctx context.Context, userID int64) ([]User, error)
	ReorderProjects(context.Context, []int64) ([]Project, error)
	UpdateBoardSettings(context.Context, BoardSettings) (BoardSettings, []Item, error)
	// PatchBoardSettings changes the layout and the mobile column of projectID, or of the project that is
	// active after the patch when it is 0.
	PatchBoardSettings(ctx context.Context, patch BoardSettingsPatch, projectID int64) (BoardSettings, []Item, error)
	History(context.Context, int64, int64, int64) (HistoryPage, error)
	GetItem(context.Context, int64) (Item, error)
	GetItemByNumber(context.Context, int64, int64) (Item, error)
	// GetItemACLByNumber loads CanView columns only (no description, PR, related, labels).
	GetItemACLByNumber(ctx context.Context, number, projectID int64) (Item, error)
	// UserCanResolvePRURL is true when prURL is stored on an item (pr link or history evidence) the user may view.
	UserCanResolvePRURL(context.Context, *User, string) (bool, error)
	// UserCanResolvePRURLs batches the same check for many URLs (keys are valid URLs only).
	UserCanResolvePRURLs(ctx context.Context, user *User, urls []string) (map[string]bool, error)
	GetDeletedItem(context.Context, int64, int64) (Item, error)
	GetColumnByName(ctx context.Context, projectID int64, name string) (Column, error)
	CreateItem(context.Context, ItemInput) (Item, error)
	UpdateItem(context.Context, int64, ItemPatch) (Item, error)
	DeleteItem(context.Context, int64) error
	HardDeleteItem(context.Context, int64) error
	HardDeleteTrashItem(context.Context, int64, int64) error
	ListTrash(context.Context, int64) ([]TrashEntry, error)
	RestoreItem(context.Context, int64, int64) (Item, error)
	PurgeExpiredTrash(context.Context) (int64, error)
	CreateColumn(ctx context.Context, projectID int64, name string) (Column, error)
	ReorderColumns(ctx context.Context, projectID int64, columnIDs []int64) ([]Column, error)
	ReorderItems(context.Context, []ItemColumnOrder) ([]Item, error)
	Backlog(context.Context) ([]Item, error)
	// BacklogForProject lists living backlog items for projectID without changing active.
	BacklogForProject(context.Context, int64) ([]Item, error)
	// ReorderBacklog applies a full ordering of the active project's backlog and returns only the cards whose
	// position changed (list-shaped, ascending by new position; empty when nothing changed).
	ReorderBacklog(context.Context, []int64) ([]Item, error)
	// BacklogOrder lists the active project's living backlog cards in backlog order, carrying only id and the
	// ACL columns (view/edit access, creator). It is the cheap read the reorder handler needs to merge hidden
	// cards into the submitted order and to check edit rights.
	BacklogOrder(context.Context) ([]Item, error)
	// ListLivingItemsAfter returns up to limit living (not deleted, not archived) items
	// with id > afterID in ascending id order. limit <= 0 is an error.
	ListLivingItemsAfter(ctx context.Context, afterID int64, limit int) ([]Item, error)
	// UserInAdminProject answers whether the user is a member of a project of an admin.
	UserInAdminProject(ctx context.Context, userID int64) (bool, error)
	ListCommandTemplates(context.Context) ([]CommandTemplate, error)
	CreateCommandTemplate(context.Context, CommandTemplateInput) (CommandTemplate, error)
	UpdateCommandTemplate(context.Context, int64, CommandTemplatePatch) (CommandTemplate, error)
	DeleteCommandTemplate(context.Context, int64) error
	ListItemTemplates(context.Context, int64) ([]ItemTemplate, error)
	GetItemTemplate(context.Context, int64, int64) (ItemTemplate, error)
	EnsureItemTemplateSeeds(context.Context, int64) error
	ListItemTemplatesEnsuringSeeds(context.Context, int64) ([]ItemTemplate, error)
	CreateItemTemplate(context.Context, int64, ItemTemplateInput) (ItemTemplate, error)
	UpdateItemTemplate(context.Context, int64, int64, ItemTemplatePatch) (ItemTemplate, error)
	DeleteItemTemplate(context.Context, int64, int64) error
	ReorderItemTemplates(context.Context, int64, []int64) ([]ItemTemplate, error)
	ListRoadmapNodes(context.Context, int64) ([]RoadmapNodeRecord, error)
	GetRoadmapNode(context.Context, int64, int64) (RoadmapNodeRecord, error)
	CreateRoadmapNode(context.Context, int64, RoadmapNodeInput) (RoadmapNodeRecord, error)
	UpdateRoadmapNode(context.Context, int64, int64, RoadmapNodePatch) (RoadmapNodeRecord, error)
	DeleteRoadmapNode(context.Context, int64, int64) error
	ListRoadmapItemLinks(context.Context, int64) ([]RoadmapItemLink, error)
	// ListRoadmapItemLinksForNodes is ListRoadmapItemLinks for many nodes, keyed by node id. A node without links
	// has no key; each node's links are ordered by item number. Chunked at relatedPeerBatchSize.
	ListRoadmapItemLinksForNodes(context.Context, []int64) (map[int64][]RoadmapItemLink, error)
	ReplaceRoadmapNodeItems(context.Context, int64, int64, []int64) error
	SetRoadmapNodeVerified(context.Context, int64, int64) (RoadmapNodeRecord, error)
	ClearRoadmapNodeVerified(context.Context, int64, int64) (RoadmapNodeRecord, error)
	ClearRoadmapVerifiedIfNeededForItems(context.Context, []int64) error
	ListRoadmapEdges(context.Context, int64) ([]RoadmapNodeEdge, error)
	ReplaceRoadmapEdges(context.Context, int64, []RoadmapEdgeInput) ([]RoadmapNodeEdge, error)
	// ListLabels returns the labels of one project, none when the caller may not use it.
	ListLabels(ctx context.Context, projectID int64) ([]Label, error)
	// ListUsableLabels returns the labels of every project the caller may use.
	ListUsableLabels(ctx context.Context) ([]Label, error)
	// CreateLabel fails with ErrProject when the caller may not use the project.
	CreateLabel(ctx context.Context, projectID int64, in LabelInput) (Label, error)
	// UpdateLabel and DeleteLabel fail with ErrNotFound for a label of a project the caller may not use.
	UpdateLabel(ctx context.Context, id int64, p LabelPatch) (Label, error)
	DeleteLabel(ctx context.Context, id int64) error
	ListItemCommandTemplates(context.Context, int64) ([]CommandTemplate, error)
	ReplaceItemCommandTemplates(context.Context, int64, []int64) ([]CommandTemplate, error)
	ListCommandTemplateDefaults(context.Context) ([]int64, error)
	ReplaceCommandTemplateDefaults(context.Context, []int64) ([]int64, error)
	ApplyCommandTemplatesToAllItems(context.Context, []int64) error
	// The list filter and the header menu the user of ctx keeps for one project. Without a user the
	// reads give the defaults, and for project 0 (none usable) empty ones.
	GetListFilter(ctx context.Context, projectID int64) (WorkspaceListFilters, error)
	PutListFilter(ctx context.Context, projectID int64, in WorkspaceListFilters) (WorkspaceListFilters, error)
	GetHeaderMenu(ctx context.Context, projectID int64) (WorkspaceHeaderMenu, error)
	PutHeaderMenu(ctx context.Context, projectID int64, in WorkspaceHeaderMenu) (WorkspaceHeaderMenu, error)
	ListComments(context.Context, int64) ([]Comment, error)
	ListCommentsPage(context.Context, int64, int64) (CommentPage, error)
	GetComment(context.Context, int64, int64) (Comment, error)
	CreateComment(context.Context, int64, string, string, int64) (Comment, error)
	UpdateComment(context.Context, int64, int64, *string) (Comment, error)
	DeleteComment(context.Context, int64, int64) error
	ListAIMessages(context.Context, int64) ([]AIMessage, error)
	AppendAITurn(ctx context.Context, itemID int64, userBody, assistantBody string, inTok, outTok int64) error
	ClearAIMessages(context.Context, int64) error
	// Project chat history is kept in conversations that belong to one project × user. Every one
	// of these is narrowed by project and user (and the conversation, where one is named): they
	// never touch another user's or project's conversations or messages.
	// ListProjectAIConversations: newest update first (same time: larger id first), at most 100.
	ListProjectAIConversations(ctx context.Context, projectID, userID int64) ([]ProjectAIConversation, error)
	// GetProjectAIConversation: ErrNotFound when it is missing, another user's or another project's.
	GetProjectAIConversation(ctx context.Context, projectID, userID, conversationID int64) (ProjectAIConversation, error)
	// LatestProjectAIConversation: the first of the list, nil when there is none.
	LatestProjectAIConversation(ctx context.Context, projectID, userID int64) (*ProjectAIConversation, error)
	ListProjectAIMessages(ctx context.Context, projectID, userID, conversationID int64) ([]ProjectAIMessage, error)
	// AppendProjectAITurn stores one exchange in the conversation and returns that conversation.
	// With a nil conversationID, or when that conversation is gone, it creates one named turn.Title
	// (and then keeps the 100 most recently updated). A conversation keeps its newest 200 messages.
	AppendProjectAITurn(ctx context.Context, projectID, userID int64, conversationID *int64, turn ProjectAITurn) (ProjectAIConversation, error)
	// ReplaceAndAppendProjectAITurn deletes messages with id >= replaceFromMessageID in the
	// conversation (proposals CASCADE), then stores turn, in one transaction. When that
	// conversation is gone, it creates one named turn.Title like AppendProjectAITurn.
	ReplaceAndAppendProjectAITurn(ctx context.Context, projectID, userID, conversationID, replaceFromMessageID int64, turn ProjectAITurn) (ProjectAIConversation, error)
	// DeleteProjectAIConversation: ErrNotFound when it is missing, another user's or another project's.
	DeleteProjectAIConversation(ctx context.Context, projectID, userID, conversationID int64) error
	// ClearProjectAIConversations deletes all of the user's conversations in the project.
	ClearProjectAIConversations(ctx context.Context, projectID, userID int64) error
	// CreateProjectAIChatImage stores a pending compose image (message_id NULL).
	CreateProjectAIChatImage(ctx context.Context, projectID, userID int64, contentType string, data []byte) (ProjectAIChatImage, error)
	// CountPendingProjectAIChatImages counts unlinked images for project×user.
	CountPendingProjectAIChatImages(ctx context.Context, projectID, userID int64) (int, error)
	// PurgeExpiredPendingProjectAIChatImages deletes pending images with created_at <= cutoff.
	PurgeExpiredPendingProjectAIChatImages(ctx context.Context, cutoff time.Time) (int64, error)
	// GetProjectAIChatImage returns the row when it belongs to projectID×userID; else ErrNotFound.
	GetProjectAIChatImage(ctx context.Context, projectID, userID, imageID int64) (ProjectAIChatImage, []byte, error)
	// GetProjectAIChatImageMeta returns the row without its bytes when it belongs to projectID×userID;
	// else ErrNotFound. The content route builds its ETag from it and answers 304 without reading
	// the bytes. That is valid only because the image never changes after the insert (no UPDATE
	// writes bytes, content_type or created_at; a test pins it): keep it so, or change the ETag.
	GetProjectAIChatImageMeta(ctx context.Context, projectID, userID, imageID int64) (ProjectAIChatImageMeta, error)
	// AssertProjectAIChatImagesPending ensures ids are pending (message_id NULL) for the owner.
	AssertProjectAIChatImagesPending(ctx context.Context, projectID, userID int64, ids []int64) error
	// ListProjectAIChatImagesByMessageIDs returns image bytes keyed by message_id (ordered by image id).
	ListProjectAIChatImagesByMessageIDs(ctx context.Context, projectID, userID int64, messageIDs []int64) (map[int64][]ChatImage, error)
	// UpdateProjectAIProposal changes a proposal's state (proposalTransitionAllowed). ErrNotFound
	// when it is missing, another user's or another project's; ErrProposalConflict (with the
	// current proposal) when the current state does not allow the change.
	UpdateProjectAIProposal(ctx context.Context, projectID, userID, proposalID int64, change ProjectAIProposalChange) (ProjectAIProposal, error)
	// SearchProjectItems filters and orders the project's items (trash excluded, archive included) that
	// search.Viewer may view (same meaning as CanView). Row count follows search.FetchLimit (default 201).
	SearchProjectItems(ctx context.Context, projectID int64, search ItemSearch) ([]Item, error)
	// SearchViewableItems is SearchProjectItems across every project (item CanView only).
	// Comment-body matches are always omitted.
	SearchViewableItems(ctx context.Context, search ItemSearch) ([]Item, error)
	// CountItemSearch is how many items SearchProjectItems (projectID > 0) or SearchViewableItems
	// (projectID 0) would match, whatever search.FetchLimit says (it is ignored).
	CountItemSearch(ctx context.Context, projectID int64, search ItemSearch) (int, error)
	AddAIUsage(ctx context.Context, requests, inTok, outTok int64) error
	GetAIUsage(context.Context) (AIUsage, error)
	HiddenChatModels(context.Context, int64) ([]ChatModelID, error)
	SetHiddenChatModels(context.Context, int64, []ChatModelID) error
	SetAICreditLimit(ctx context.Context, limit *int64) error
	// ReserveAIDailyUse counts one AI use of the user on day (a date in Asia/Tokyo, 2006-01-02) and
	// reports whether it is within limit. ReleaseAIDailyUse gives a reserved use back.
	ReserveAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error)
	ReleaseAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string) error
	// AIDailyUses is how many uses of each kind the user has on day, or on a later day that
	// was already counted (an instance whose clock is behind sees the newer day). A kind without a use may be missing.
	AIDailyUses(ctx context.Context, userID int64, day string) (map[AIDailyKind]int, error)
	// ReserveSharedAIUse adds one use to the count that sign-ups and trials share on day, and returns the
	// new count. ok is false, and nothing is added, when limit is already reached. ReleaseSharedAIUse gives
	// a use back.
	ReserveSharedAIUse(ctx context.Context, day string, limit int) (used int, ok bool, err error)
	ReleaseSharedAIUse(ctx context.Context, day string) error
	SharedAIUses(ctx context.Context, day string) (int, error)
	// SignedUpThemselves reports whether the user made the account in sign-up. It is false for a trial.
	SignedUpThemselves(ctx context.Context, userID int64) (bool, error)
	ListAttachments(context.Context, int64) ([]Attachment, error)
	CreateAttachment(ctx context.Context, blobs BlobStorage, itemID int64, field string, commentID *int64, name, contentType string, size int64, body io.Reader, userID *int64) (Attachment, error)
	GetAttachment(ctx context.Context, itemID, id int64) (Attachment, error)
	OpenAttachmentContent(ctx context.Context, blobs BlobStorage, itemID, id int64) (io.ReadCloser, string, error)
	DeleteAttachment(ctx context.Context, blobs BlobStorage, itemID, attachmentID, itemNumber int64) error
	ListAttachmentObjectKeysByItemID(context.Context, int64) ([]string, error)
	ListAttachmentObjectKeysByCommentID(context.Context, int64) ([]string, error)
	ListAttachmentObjectKeysForExpiredTrash(ctx context.Context, projectID int64) ([]string, error)
	AttachmentObjectKeyExists(ctx context.Context, objectKey string) (bool, error)
	CountUsers(context.Context) (int64, error)
	ListUsers(context.Context) ([]User, error)
	GetUser(context.Context, int64) (User, error)
	GetUserByLoginName(context.Context, string) (User, error)
	GoogleLinked(context.Context, int64) (bool, error)
	LinkGoogle(context.Context, int64, string) error
	UserByGoogleSubject(context.Context, string) (User, error)
	GitHubLinked(context.Context, int64) (bool, error)
	LinkGitHub(context.Context, int64, int64) error
	UserByGitHubID(context.Context, int64) (User, error)
	OAuthLinked(ctx context.Context, provider string, userID int64) (bool, error)
	LinkOAuth(ctx context.Context, provider string, userID int64, subject string) error
	UserByOAuthSubject(ctx context.Context, provider, subject string) (User, error)
	UserByFirebaseUID(context.Context, string) (User, error)
	CreateUser(context.Context, UserCreateInput) (User, error)
	// SignUpUser creates a member account for someone who signed up from the network ipBucket. in comes
	// from normalizeSignUp. It returns ErrSignUpNetworkLimit, ErrSignUpDailyLimit or ErrSignUpBusy, or
	// ErrLoginNameTaken for a name that is not available (see loginNameUnavailable).
	SignUpUser(ctx context.Context, in UserCreateInput, ipBucket string, quota AccountQuota, now time.Time) (User, error)
	// StartTrial creates a temporary member account (User.Trial is set) for the network ipBucket. It returns
	// ErrTrialNetworkLimit, ErrTrialDailyLimit or ErrTrialBusy.
	StartTrial(ctx context.Context, ipBucket string, quota AccountQuota, now time.Time) (User, error)
	// CountTrialWrite counts a request of a trial that changes something, or returns ErrTrialWriteLimit.
	CountTrialWrite(ctx context.Context, userID int64) error
	// PurgeTrials deletes the trials that ended by endedBy (nil: every trial) with all they made, at most
	// max of them (0: no limit), and returns how many it deleted. One that fails does not stop the others.
	PurgeTrials(ctx context.Context, endedBy *time.Time, max int) (int64, error)
	// UpdateUser and AddProjectMember return ErrNotFound for a trial account.
	UpdateUser(context.Context, int64, UserPatch, int64) (User, error)
	InsertSecurityAuditEvent(context.Context, SecurityAuditEvent) error
	ListSecurityAuditEvents(context.Context, int) ([]SecurityAuditEvent, error)
	// ChangeOwnPassword verifies currentPassword, sets newPassword, and clears all sessions for the user.
	// Callers create a new session after RecordSuccess (login limiter order).
	ChangeOwnPassword(ctx context.Context, userID int64, currentPassword, newPassword string, now time.Time) (User, error)
	CountEnabledAdmins(context.Context) (int64, error)
	CreateSession(context.Context, int64, time.Time) (Session, error)
	DeleteSession(context.Context, string) error
	// DeleteSessionsForUser deletes only the sessions. Do not use it to invalidate credentials: use
	// RevokeSessionsAndAPIKeysForUser, which also revokes the API keys.
	DeleteSessionsForUser(context.Context, int64) error
	// RevokeSessionsAndAPIKeysForUser deletes every session and revokes every active API key of the user in one transaction.
	RevokeSessionsAndAPIKeysForUser(ctx context.Context, userID int64) error
	PurgeExpiredSessions(context.Context, time.Time) (int64, error)
	UserBySessionID(context.Context, string, time.Time) (User, error)
	CreateProjectAPIKey(ctx context.Context, userID, projectID int64, name string) (APIKeyCreated, error)
	CreateAPIKey(ctx context.Context, userID int64, name string) (APIKeyCreated, error)
	ListAPIKeys(ctx context.Context, userID int64) ([]APIKey, error)
	RevokeAPIKey(ctx context.Context, userID, keyID int64) error
	UserByAPIKeyHash(ctx context.Context, keyHash string) (User, APIKey, error)
	TouchAPIKeyLastUsed(ctx context.Context, keyID int64, now time.Time) error
	ListACLEntriesForItems(context.Context, []int64) (map[int64]ItemACL, error)
	// ListItemACLByIDs returns the CanView columns of living items keyed by id. Trashed and unknown ids are absent;
	// archived items are returned. Chunked at relatedPeerBatchSize.
	ListItemACLByIDs(context.Context, []int64) (map[int64]Item, error)
	// ListRelatedPeersForView loads the columns needed for CanView, plus the title (GET /api/item-titles), keyed by
	// (project, number).
	// Missing peers are absent, trashed ones have DeletedAt. Chunked; does not load description or nested relations.
	ListRelatedPeersForView(context.Context, []RelatedPeerKey) (map[RelatedPeerKey]Item, error)
	ReplaceItemACL(context.Context, int64, string, string, []int64, []int64) (Item, error)
	ListSprints(context.Context, int64) ([]Sprint, error)
	GetSprint(context.Context, int64) (Sprint, error)
	CreateSprint(context.Context, SprintCreateInput) (Sprint, error)
	UpdateSprint(context.Context, int64, SprintPatch) (Sprint, error)
	DeleteSprint(context.Context, int64) error
	ReplaceSprintItems(context.Context, int64, []int64, []int64) (Sprint, error)
	ActivateSprint(context.Context, int64) (Sprint, error)
	CompleteSprint(context.Context, int64, *int) (Sprint, error)
	CountSprintsForProject(context.Context, int64) (int64, error)
	DeleteSprintItemsForItem(context.Context, int64) error
	ListSprintWeeklyRules(context.Context, int64) ([]SprintWeeklyRule, error)
	DisableSprintWeeklyRule(context.Context, int64, int64) (SprintWeeklyRule, error)
	RunWeeklySprints(context.Context) (created int, err error)
	ListRecurringRules(context.Context, int64) ([]RecurringRule, error)
	CreateRecurringRule(context.Context, int64, RecurringRuleInput) (RecurringRule, error)
	UpdateRecurringRule(context.Context, int64, int64, RecurringRulePatch) (RecurringRule, error)
	DeleteRecurringRule(context.Context, int64, int64) error
	RunRecurring(context.Context) (created, skipped, failed int, err error)
	GetWeeklyReport(context.Context, int64, time.Time) (WeeklyReport, error)
	PutWeeklyReport(context.Context, int64, time.Time, WeeklyReportFields) (WeeklyReport, error)
	ListWeeklyReportSuggestions(context.Context, User, time.Time) ([]WeeklyReportSuggestion, error)
	CoverageRepository
	CodeLineRepository
	ListPerfRecords(context.Context, int64) ([]PerfRecord, error)
	GetPerfRecord(context.Context, int64, int64) (PerfRecord, error)
	CreatePerfRecord(context.Context, int64, int64, PreparedPerfInput) (PerfRecord, error)
	DeletePerfRecord(context.Context, int64, int64) error
}
