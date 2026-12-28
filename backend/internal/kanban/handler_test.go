package kanban

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memoryRepo struct {
	keyMu                sync.Mutex
	accountLinkMu        sync.Mutex
	googleSubjects       map[int64]string
	githubIDs            map[int64]int64
	oauthSubjects        map[oauthAccountKey]string
	columns              []Column
	cards                map[int64]Item
	next                 int64
	templates            []CommandTemplate
	nextTemplateID       int64
	itemTemplates        []ItemTemplate
	nextItemTemplateID   int64
	itemTemplateSeedFail error
	roadmapNodes         []RoadmapNodeRecord
	roadmapNodeItems     map[int64][]int64
	roadmapEdges         []RoadmapNodeEdge
	nextRoadmapNodeID    int64
	nextRoadmapEdgeID    int64
	labels               []Label
	nextLabelID          int64
	cardTemplateIDs      map[int64][]int64
	defaultTemplateIDs   []int64
	settings             BoardSettings
	userActive           map[int64]int64  // user_active_projects
	hiddenProjects       map[viewKey]bool // user_hidden_projects
	techDocs             map[int64]ProjectTechDoc
	signups              []memorySignUp         // user_signups
	trials               map[int64]*memoryTrial // trial_users, by user
	createSessionFail    error
	// members is project_members: project ids by user. nil puts everyone in every project, which is
	// what the tests that are not about membership expect.
	members                  map[int64][]int64
	invitations              []memoryInvitation // project_invitations
	nextInvitationID         int64
	settingsFail             error
	boardMetaFail            error
	boardCalls               atomic.Int64
	activeIDCalls            atomic.Int64
	columnsCalls             atomic.Int64
	getItemCalls             atomic.Int64
	aclListCalls             atomic.Int64
	boardForProjectCalls     atomic.Int64
	boardMetaCalls           atomic.Int64
	backlogCalls             atomic.Int64
	backlogOrderCalls        atomic.Int64
	getItemByNumberCalls     atomic.Int64
	revisionReads            atomic.Int64
	revisionBumps            atomic.Int64
	revisionReadFail         atomic.Bool
	revisionBumpFail         atomic.Bool
	revision                 atomic.Int64
	aclListFail              error
	listFilters              map[viewKey]WorkspaceListFilters
	headerMenus              map[viewKey]WorkspaceHeaderMenu
	weeklyReports            map[weeklyReportKey]memoryWeeklyReport
	projects                 []Project
	drawMyMapEmbedURLs       map[int64]string
	nextProject              int64
	comments                 map[int64]Comment
	nextCommentID            int64
	users                    []User
	nextUserID               int64
	securityAuditEvents      []SecurityAuditEvent
	nextSecurityAuditID      int64
	listSecurityAuditFail    error
	getProjectFail           error
	getDrawMyMapEmbedFail    error
	attachmentKeyExistsFail  error
	attachmentKeyExists      map[string]bool
	sessions                 map[string]Session
	apiKeys                  map[int64]APIKey
	nextAPIKeyID             int64
	aclEntries               map[int64]ItemACL
	sprints                  map[int64]Sprint
	sprintItems              map[int64][]int64
	nextSprintID             int64
	sprintWeeklyRules        map[int64]SprintWeeklyRule
	sprintWeeklyRuleBySprint map[int64]int64 // sprintID → ruleID (MySQL weekly_rule_id parity)
	nextSprintWeeklyRuleID   int64
	recurringRules           map[int64]RecurringRule
	nextRecurringID          int64
	coverageRecords          map[int64]CoverageRecord
	nextCoverageID           int64
	codeLineRecords          map[int64]CodeLineRecord
	nextCodeLineID           int64
	perfRecords              map[int64]PerfRecord
	nextPerfID               int64
	attachments              map[int64]memoryAttachment
	nextAttachmentID         int64
	aiMessages               map[int64]AIMessage
	nextAIMessageID          int64
	hiddenChatModels         map[int64][]ChatModelID
	aiUsageMu                sync.Mutex
	aiDaily                  map[aiDailyKey]aiDailyRow
	aiDailyErr               error // returned by the three daily use methods
	aiShared                 aiDailyRow
	aiSharedErr              error // returned by the three shared use methods
	signedUpErr              error // returned by SignedUpThemselves
	aiUsage                  AIUsage
	projectAIMessages        map[int64]memoryProjectAIMessage
	// project chat conversations (ai_project_chat_memory_test.go)
	projectAIConversations      map[int64]memoryProjectAIConversation
	nextProjectAIConversationID int64
	projectAIClock              time.Time
	projectAIProposals          map[int64]memoryProjectAIProposal
	nextProjectAIProposalID     int64
	projectAIChatImages         map[int64]memoryProjectAIChatImage
	nextProjectAIChatImageID    int64
	listLivingFail              error
	// evidenceURLs is test-only history evidence for PR title ACL (MySQL contract parity).
	evidenceURLs     map[int64][]string
	updateItemFail   error
	updateItemFailID int64

	// maxProjectAttachmentBytes lowers the per-project attachment quota when > 0 (see quotaOrDefault).
	maxProjectAttachmentBytes int64
}

func fresh() *memoryRepo {
	hash, err := HashPassword("test-password")
	if err != nil {
		panic(err)
	}
	now := time.Now().UTC()
	m := &memoryRepo{
		columns:            []Column{{ID: 1, Name: "Todo"}, {ID: 2, Name: "Doing"}, {ID: 3, Name: "Done"}},
		cards:              map[int64]Item{},
		next:               1,
		nextTemplateID:     1,
		nextItemTemplateID: 1,
		cardTemplateIDs:    map[int64][]int64{},
		settings:           BoardSettings{CardLayout: CardLayoutPack, MobileBoardColumnID: 1, ActiveProjectID: 1, PasswordMaxAgeDays: DefaultPasswordMaxAgeDays},
		projects: []Project{{
			ID: 1, Name: "メイン", Position: 0,
			RoadmapView: RoadmapViewMembers, RoadmapEdit: RoadmapEditMembers,
		}},
		nextProject:     2,
		comments:        map[int64]Comment{},
		nextCommentID:   1,
		aiMessages:      map[int64]AIMessage{},
		nextAIMessageID: 1,
		users: []User{{
			ID: 1, LoginName: "admin", DisplayName: "admin",
			PasswordHash: hash, Role: RoleAdmin, Disabled: false,
			PasswordChangedAt: now, CreatedAt: now, UpdatedAt: now,
		}},
		nextUserID: 2,
		sessions:   map[string]Session{},
		aclEntries: map[int64]ItemACL{},
		userActive: map[int64]int64{},
	}
	m.putSession(Session{ID: HandlerTestSessionID, UserID: 1, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	return m
}
func (m *memoryRepo) living(c Item) bool {
	return c.DeletedAt == nil
}

func (m *memoryRepo) Board(ctx context.Context) (Board, error) {
	m.boardCalls.Add(1)
	return m.boardForScope(ctx, 0)
}

func (m *memoryRepo) BoardForProject(ctx context.Context, projectID int64) (Board, error) {
	m.boardForProjectCalls.Add(1)
	if !m.usableProject(ctx, projectID) {
		return Board{}, ErrProject
	}
	return m.boardForScope(ctx, projectID)
}

// columnsIn are the columns of a project. A column without ProjectID stands for one of that name (and,
// unlike in MySQL, that id) in every project: most tests do not care which project they are in.
func (m *memoryRepo) columnsIn(projectID int64) projectColumns {
	out := projectColumns{}
	for _, c := range m.sortedColumns() {
		if projectID > 0 && (c.ProjectID == 0 || c.ProjectID == projectID) {
			c.ProjectID, c.ProjectIDs = projectID, []int64{projectID}
			out = append(out, c)
		}
	}
	return out
}

// sortedColumns returns a copy of the columns ordered by position, then id.
func (m *memoryRepo) sortedColumns() []Column {
	cols := slices.Clone(m.columns)
	slices.SortFunc(cols, func(a, b Column) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return cols
}

func (m *memoryRepo) BoardMeta(ctx context.Context) (BoardMeta, error) {
	m.boardMetaCalls.Add(1)
	if m.boardMetaFail != nil {
		return BoardMeta{}, m.boardMetaFail
	}
	return m.metaOf(ctx, m.resolvedActive(ctx)), nil
}

func (m *memoryRepo) metaOf(ctx context.Context, projectID int64) BoardMeta {
	cols := m.columnsIn(projectID)
	return BoardMeta{Columns: cols, Settings: m.resolvedSettings(ctx, cols)}
}

func (m *memoryRepo) BoardMetaForProject(ctx context.Context, projectID int64) (BoardMeta, error) {
	m.boardMetaCalls.Add(1)
	if m.boardMetaFail != nil {
		return BoardMeta{}, m.boardMetaFail
	}
	if !m.usableProject(ctx, projectID) {
		return BoardMeta{}, ErrProject
	}
	return m.metaOf(ctx, projectID), nil
}

func (m *memoryRepo) ActiveProjectID(ctx context.Context) (int64, error) {
	m.activeIDCalls.Add(1)
	return m.resolvedActive(ctx), nil
}

func (m *memoryRepo) Columns(ctx context.Context) ([]Column, error) {
	m.columnsCalls.Add(1)
	out := []Column{}
	for _, p := range m.usableProjects(ctx) {
		out = append(out, m.columnsIn(p.ID)...)
	}
	return out, nil
}

// listShapedWithLimit は一覧形。説明を先頭 maxRunes 文字に切り、ソリューションは空。
func listShapedWithLimit(it Item, maxRunes int) Item {
	if r := []rune(it.Description); len(r) > maxRunes {
		it.Description = string(r[:maxRunes])
	}
	it.Solution = ""
	return it
}

func listShaped(it Item) Item {
	return listShapedWithLimit(it, listDescriptionRunes)
}

func boardListShaped(it Item) Item {
	return listShapedWithLimit(it, boardListDescriptionRunes)
}

func (m *memoryRepo) boardForScope(ctx context.Context, itemProjectID int64) (Board, error) {
	scope, err := resolveItemListScope(m.resolvedActive(ctx), itemProjectID, m.usableProjects(ctx))
	if err != nil {
		return Board{}, err
	}
	cols := m.columnsIn(scope)
	settings := m.resolvedSettings(ctx, cols)
	b := Board{Columns: cols, Items: []Item{}, Settings: settings}
	for _, c := range m.cards {
		if m.living(c) && c.ArchivedAt == nil && m.cardProjectID(c) == scope {
			b.Items = append(b.Items, boardListShaped(c))
		}
	}
	slices.SortFunc(b.Items, func(a, b Item) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return b, nil
}
func (m *memoryRepo) PatchBoardSettings(ctx context.Context, patch BoardSettingsPatch, projectID int64) (BoardSettings, []Item, error) {
	if m.settingsFail != nil {
		return BoardSettings{}, nil, m.settingsFail
	}
	prev := normalizeCardLayout(m.settings.CardLayout)
	projects := m.usableProjects(ctx)
	target, err := patchTarget(projectID, patch, m.userSettings(ctx).ActiveProjectID, projects)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	cols := m.columnsIn(target)
	next, err := applyBoardSettingsPatch(m.userSettings(ctx), cols, projects, patch)
	if err != nil {
		return BoardSettings{}, nil, err
	}
	if patch.CardLayout != nil {
		m.settings.CardLayout = next.CardLayout
	}
	if patch.MobileBoardColumnID != nil {
		m.settings.MobileBoardColumnID = next.MobileBoardColumnID
	}
	if patch.ActiveProjectID != nil {
		if u, ok := CurrentUser(ctx); ok {
			m.userActive[u.ID] = next.ActiveProjectID
		} else {
			m.settings.ActiveProjectID = next.ActiveProjectID
		}
	}
	if patch.PasswordMaxAgeDays != nil {
		m.settings.PasswordMaxAgeDays = next.PasswordMaxAgeDays
	}
	settings := m.resolvedSettings(ctx, cols)
	if !(prev == CardLayoutFree && m.settings.CardLayout == CardLayoutPack) {
		return settings, nil, nil
	}
	for _, col := range m.columns {
		var ids []int64
		for _, c := range m.cards {
			if c.ColumnID == col.ID {
				ids = append(ids, c.ID)
			}
		}
		slices.SortFunc(ids, func(a, b int64) int {
			ca, cb := m.cards[a], m.cards[b]
			if c := cmp.Compare(ca.OffsetY, cb.OffsetY); c != 0 {
				return c
			}
			if c := cmp.Compare(ca.Position, cb.Position); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		for pos, id := range ids {
			c := m.cards[id]
			c.Position = pos
			m.cards[id] = c
		}
	}
	// Match MySQL PatchBoardSettings: listOrderedCards uses cardListFields (500), not board 160.
	items := []Item{}
	for _, c := range m.cards {
		if m.living(c) && c.ArchivedAt == nil && m.cardProjectID(c) == target {
			items = append(items, listShaped(c))
		}
	}
	slices.SortFunc(items, func(a, b Item) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return m.resolvedSettings(ctx, cols), items, nil
}

func (m *memoryRepo) UpdateBoardSettings(ctx context.Context, in BoardSettings) (BoardSettings, []Item, error) {
	patch := BoardSettingsPatch{CardLayout: &in.CardLayout}
	if in.MobileBoardColumnID > 0 {
		id := in.MobileBoardColumnID
		patch.MobileBoardColumnID = &id
	}
	if in.ActiveProjectID > 0 {
		id := in.ActiveProjectID
		patch.ActiveProjectID = &id
	}
	return m.PatchBoardSettings(ctx, patch, 0)
}

// userSettings matches loadUserBoardSettings.
func (m *memoryRepo) userSettings(ctx context.Context) BoardSettings {
	settings := m.settings
	if u, ok := CurrentUser(ctx); ok && m.userActive[u.ID] != 0 {
		settings.ActiveProjectID = m.userActive[u.ID]
	}
	return settings
}
func (m *memoryRepo) resolvedActive(ctx context.Context) int64 {
	return resolveActiveProjectID(m.userSettings(ctx).ActiveProjectID, m.usableProjects(ctx))
}
func (m *memoryRepo) resolvedSettings(ctx context.Context, cols []Column) BoardSettings {
	layout := m.settings.CardLayout
	if layout == "" {
		layout = CardLayoutPack
	}
	return BoardSettings{
		CardLayout:          normalizeCardLayout(layout),
		MobileBoardColumnID: resolveMobileBoardColumnID(m.settings.MobileBoardColumnID, cols),
		ActiveProjectID:     m.resolvedActive(ctx),
		PasswordMaxAgeDays:  m.settings.PasswordMaxAgeDays,
	}
}
func (m *memoryRepo) cardProjectID(c Item) int64 {
	if c.ProjectID != 0 {
		return c.ProjectID
	}
	return 1
}
func (m *memoryRepo) validProject(id int64) bool {
	for _, p := range m.projects {
		if p.ID == id {
			return true
		}
	}
	return false
}
func (m *memoryRepo) GetItem(_ context.Context, id int64) (Item, error) {
	m.getItemCalls.Add(1)
	c, ok := m.cards[id]
	if !ok || !m.living(c) {
		return Item{}, ErrNotFound
	}
	return c, nil
}
func (m *memoryRepo) validColumn(projectID, id int64) bool {
	_, err := projectColumns(m.columnsIn(projectID)).byID(id)
	return err == nil
}
func (m *memoryRepo) nextPosition(columnID, projectID int64) int {
	maxPos := -1
	for _, c := range m.cards {
		if c.ColumnID == columnID && m.cardProjectID(c) == projectID && c.Position > maxPos {
			maxPos = c.Position
		}
	}
	return maxPos + 1
}
func (m *memoryRepo) nextBacklog(projectID int64) int {
	maxBacklog := -1
	for _, c := range m.cards {
		if m.cardProjectID(c) == projectID && c.BacklogPosition > maxBacklog {
			maxBacklog = c.BacklogPosition
		}
	}
	return maxBacklog + 1
}
func (m *memoryRepo) nextFreeOffset(columnID, projectID int64) int {
	maxOffset := -freePlacementStepY
	found := false
	for _, c := range m.cards {
		if c.ColumnID != columnID || m.cardProjectID(c) != projectID {
			continue
		}
		found = true
		if c.OffsetY > maxOffset {
			maxOffset = c.OffsetY
		}
	}
	if !found {
		return 0
	}
	next := maxOffset + freePlacementStepY
	if next > MaxOffsetY {
		return MaxOffsetY
	}
	return next
}
func (m *memoryRepo) compactColumn(columnID, projectID int64) {
	var ids []int64
	for _, c := range m.cards {
		if c.ColumnID == columnID && m.cardProjectID(c) == projectID {
			ids = append(ids, c.ID)
		}
	}
	slices.SortFunc(ids, func(a, b int64) int {
		ca, cb := m.cards[a], m.cards[b]
		if c := cmp.Compare(ca.Position, cb.Position); c != 0 {
			return c
		}
		return cmp.Compare(a, b)
	})
	for pos, id := range ids {
		c := m.cards[id]
		c.Position = pos
		m.cards[id] = c
	}
}
func (m *memoryRepo) CreateItem(ctx context.Context, in ItemInput) (Item, error) {
	projectID := m.resolvedActive(ctx)
	if in.ProjectID != nil {
		if *in.ProjectID <= 0 || !m.usableProject(ctx, *in.ProjectID) {
			return Item{}, ErrProject
		}
		projectID = *in.ProjectID
	}
	if projectID <= 0 {
		return Item{}, ErrProject
	}
	if !m.validColumn(projectID, in.ColumnID) {
		return Item{}, ErrColumn
	}
	if err := m.checkItemRoom(ctx, projectID); err != nil {
		return Item{}, err
	}
	urls := append([]string(nil), in.PRURLs...)
	if urls == nil {
		urls = []string{}
	}
	labels, err := m.resolveLabels(projectID, in.LabelIDs)
	if err != nil {
		return Item{}, err
	}
	related := append([]RelatedItem(nil), in.RelatedItems...)
	if related == nil {
		related = []RelatedItem{}
	}
	offsetY := 0
	if normalizeCardLayout(m.settings.CardLayout) == CardLayoutFree {
		offsetY = m.nextFreeOffset(in.ColumnID, projectID)
	}
	id := m.next
	m.next++
	c := Item{
		Number: m.nextItemNumber(projectID), ID: id, ColumnID: in.ColumnID, ProjectID: projectID,
		Title: in.Title, Description: in.Description, Solution: in.Solution, PRURLs: urls, RelatedItems: related,
		Position: m.nextPosition(in.ColumnID, projectID), OffsetY: offsetY, Assignee: in.Assignee,
		CloseReason: in.CloseReason, Favorite: in.Favorite, BacklogPosition: m.nextBacklog(projectID),
		ViewAccess: ViewAccessOpen, EditAccess: EditAccessOpen, CreatedByUserID: in.CreatedByUserID,
		Labels: labels,
	}
	m.cards[c.ID] = c
	m.cardTemplateIDs[c.ID] = append([]int64(nil), m.defaultTemplateIDs...)
	return c, nil
}
func (m *memoryRepo) nextItemNumber(projectID int64) int64 {
	var max int64
	for _, card := range m.cards {
		if m.cardProjectID(card) == projectID && card.Number > max {
			max = card.Number
		}
	}
	return max + 1
}
func (m *memoryRepo) UpdateItem(ctx context.Context, id int64, p ItemPatch) (Item, error) {
	if m.updateItemFail != nil && (m.updateItemFailID == 0 || m.updateItemFailID == id) {
		return Item{}, m.updateItemFail
	}
	c, err := m.GetItem(ctx, id)
	if err != nil {
		return c, err
	}
	if p.ProjectID != nil && (*p.ProjectID <= 0 || !m.usableProject(ctx, *p.ProjectID)) {
		return c, ErrProject
	}
	labelProject := m.cardProjectID(c)
	if p.ProjectID != nil {
		labelProject = *p.ProjectID
	}
	newLabels := c.Labels
	switch {
	case p.LabelIDs != nil:
		newLabels, err = m.resolveLabels(labelProject, *p.LabelIDs)
	case labelProject != m.cardProjectID(c):
		newLabels, err = m.moveLabels(ctx, c.Labels, labelProject)
	}
	if err != nil {
		return c, err
	}
	sourceColumn := c.ColumnID
	sourceProject := m.cardProjectID(c)
	destProject := sourceProject
	if p.ProjectID != nil {
		destProject = *p.ProjectID
	}
	destColumn, statusChanged := sourceColumn, false
	if p.ColumnID != nil || destProject != sourceProject {
		from, to, changed, err := placeInColumn(m.columnsIn(sourceProject), m.columnsIn(destProject), sourceColumn, p.ColumnID)
		if err != nil {
			return c, err
		}
		destColumn, statusChanged = to.ID, changed
		if changed {
			c.DoneAt = transitionDoneAt(c.DoneAt, from.role().Finished(), to.role().Finished(), time.Now().UTC())
		}
	}
	if destProject != sourceProject {
		if err := m.checkItemRoom(ctx, destProject); err != nil {
			return Item{}, err
		}
		c.ProjectID = destProject
		c.Number = m.nextItemNumber(destProject)
		c.ColumnID = destColumn
		c.Position = m.nextPosition(destColumn, destProject)
		c.BacklogPosition = m.nextBacklog(destProject)
		if normalizeCardLayout(m.settings.CardLayout) == CardLayoutFree {
			c.OffsetY = m.nextFreeOffset(destColumn, destProject)
		}
		_ = m.DeleteSprintItemsForItem(ctx, id)
	} else if destColumn != sourceColumn {
		c.ColumnID = destColumn
		c.Position = m.nextPosition(destColumn, destProject)
		if normalizeCardLayout(m.settings.CardLayout) == CardLayoutFree {
			c.OffsetY = m.nextFreeOffset(destColumn, destProject)
		}
		m.cards[id] = c
		m.compactColumn(sourceColumn, sourceProject)
		c = m.cards[id]
	}
	if p.Title != nil {
		c.Title = *p.Title
	}
	if p.Description != nil {
		c.Description = *p.Description
	}
	if p.Solution != nil {
		c.Solution = *p.Solution
	}
	if p.Favorite != nil {
		c.Favorite = *p.Favorite
	}
	if p.PRURLs != nil {
		c.PRURLs = append([]string(nil), (*p.PRURLs)...)
		if c.PRURLs == nil {
			c.PRURLs = []string{}
		}
	}
	if p.RelatedItems != nil {
		c.RelatedItems = append([]RelatedItem(nil), (*p.RelatedItems)...)
		if c.RelatedItems == nil {
			c.RelatedItems = []RelatedItem{}
		}
		// Bidirectional sync is MySQL-only (integration tests); memory stub stores owner rows only.
	}
	if p.Assignee != nil {
		c.Assignee = *p.Assignee
	}
	c.Labels = newLabels
	if p.CloseReason != nil {
		c.CloseReason = *p.CloseReason
	}
	if p.ClearDueAt {
		c.DueAt = nil
	} else if p.DueAt != nil {
		u := p.DueAt.UTC().Truncate(time.Minute)
		c.DueAt = &u
	}
	if statusChanged {
		m.memoryRoadmapOnColumnChange(id)
	}
	m.cards[id] = c
	return c, nil
}
func (m *memoryRepo) ReorderItems(ctx context.Context, orders []ItemColumnOrder) ([]Item, error) {
	if err := validateItemOrder(orders); err != nil {
		return nil, err
	}
	active := m.resolvedActive(ctx)
	for _, order := range orders {
		if !m.validColumn(active, order.ColumnID) {
			return nil, ErrItemOrderMismatch
		}
	}
	requested := map[int64]struct{}{}
	for _, order := range orders {
		for _, id := range order.ItemIDs {
			requested[id] = struct{}{}
		}
	}
	listed := map[int64]struct{}{}
	for _, order := range orders {
		listed[order.ColumnID] = struct{}{}
	}
	existing := map[int64]Item{}
	for _, c := range m.cards {
		if !m.living(c) {
			continue
		}
		if _, ok := listed[c.ColumnID]; ok && m.cardProjectID(c) == active {
			existing[c.ID] = c
		}
	}
	if len(existing) != len(requested) {
		return nil, ErrItemOrderMismatch
	}
	for id := range requested {
		if _, ok := existing[id]; !ok {
			return nil, ErrItemOrderMismatch
		}
	}
	for _, order := range orders {
		for pos, id := range order.ItemIDs {
			c := m.cards[id]
			columnChanged := c.ColumnID != order.ColumnID
			c.ColumnID = order.ColumnID
			c.Position = pos
			if order.OffsetYs != nil {
				c.OffsetY = (*order.OffsetYs)[pos]
			}
			m.cards[id] = c
			if columnChanged {
				m.memoryRoadmapOnColumnChange(id)
			}
		}
	}
	board, _ := m.Board(context.Background())
	return board.Items, nil
}
func (m *memoryRepo) DeleteItem(ctx context.Context, id int64) error {
	c, err := m.GetItem(ctx, id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	c.DeletedAt = &now
	m.cards[id] = c
	_ = m.DeleteSprintItemsForItem(ctx, id)
	m.memoryDeleteRoadmapLinksForItem(id)
	return nil
}

func (m *memoryRepo) HardDeleteItem(ctx context.Context, id int64) error {
	if _, ok := m.cards[id]; !ok {
		return ErrNotFound
	}
	_ = ctx
	m.memoryDeleteRoadmapLinksForItem(id)
	delete(m.cards, id)
	for cid, comment := range m.comments {
		if comment.ItemID == id {
			delete(m.comments, cid)
		}
	}
	for mid, msg := range m.aiMessages {
		if msg.ItemID == id {
			delete(m.aiMessages, mid)
		}
	}
	return nil
}

func (m *memoryRepo) HardDeleteTrashItem(ctx context.Context, id, projectID int64) error {
	c, ok := m.cards[id]
	if !ok || m.living(c) || m.cardProjectID(c) != projectID {
		return ErrNotFound
	}
	return m.HardDeleteItem(ctx, id)
}

func (m *memoryRepo) ListTrash(_ context.Context, projectID int64) ([]TrashEntry, error) {
	cutoff := trashCutoff(time.Now().UTC())
	out := []TrashEntry{}
	for _, c := range m.cards {
		if m.living(c) || m.cardProjectID(c) != projectID || c.DeletedAt == nil || !c.DeletedAt.After(cutoff) {
			continue
		}
		state := aclStateFromItem(c)
		if acl, ok := m.aclEntries[c.ID]; ok {
			state.ViewUserIDs = acl.ViewUserIDs
			state.EditUserIDs = acl.EditUserIDs
		}
		out = append(out, TrashEntry{
			TrashItem: TrashItem{ID: c.ID, Number: c.Number, Title: c.Title, ProjectID: m.cardProjectID(c), DeletedAt: *c.DeletedAt},
			ACL:       state,
		})
	}
	slices.SortFunc(out, func(a, b TrashEntry) int {
		if c := b.DeletedAt.Compare(a.DeletedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return out, nil
}

func (m *memoryRepo) RestoreItem(ctx context.Context, id, projectID int64) (Item, error) {
	c, ok := m.cards[id]
	if !ok || m.living(c) || m.cardProjectID(c) != projectID {
		return Item{}, ErrNotFound
	}
	if !m.validColumn(projectID, c.ColumnID) {
		todo, err := m.GetColumnByName(ctx, projectID, "Todo")
		if err != nil {
			return Item{}, err
		}
		c.ColumnID = todo.ID
	}
	c.DeletedAt = nil
	m.cards[id] = c
	m.memoryRoadmapOnColumnChange(id)
	return c, nil
}

func (m *memoryRepo) PurgeExpiredTrash(ctx context.Context) (int64, error) {
	return m.purgeExpiredMemory(ctx)
}

func (m *memoryRepo) purgeExpiredMemory(_ context.Context) (int64, error) {
	cutoff := trashCutoff(time.Now().UTC())
	var n int64
	for id, c := range m.cards {
		if c.DeletedAt == nil || c.DeletedAt.After(cutoff) {
			continue
		}
		delete(m.cards, id)
		for cid, comment := range m.comments {
			if comment.ItemID == id {
				delete(m.comments, cid)
			}
		}
		n++
	}
	return n, nil
}
func (m *memoryRepo) CreateColumn(ctx context.Context, projectID int64, name string) (Column, error) {
	if !m.usableProject(ctx, projectID) {
		return Column{}, ErrProject
	}
	maxPos := -1
	var maxID int64
	for _, c := range m.columnsIn(projectID) {
		if strings.EqualFold(c.Name, name) {
			return Column{}, ErrDuplicate
		}
		maxPos = max(maxPos, c.Position)
	}
	for _, c := range m.columns {
		maxID = max(maxID, c.ID)
	}
	c := Column{ProjectID: projectID, ProjectIDs: []int64{projectID}, ID: maxID + 1, Name: name, Position: maxPos + 1}
	m.columns = append(m.columns, c)
	return c, nil
}

func (m *memoryRepo) ReorderColumns(ctx context.Context, projectID int64, columnIDs []int64) ([]Column, error) {
	if err := validateColumnOrder(columnIDs); err != nil {
		return nil, err
	}
	if !m.usableProject(ctx, projectID) {
		return nil, ErrProject
	}
	if !sameColumnIDSet(m.columnsIn(projectID), columnIDs) {
		return nil, ErrColumnMismatch
	}
	for i := range m.columns {
		if pos := slices.Index(columnIDs, m.columns[i].ID); pos >= 0 {
			m.columns[i].Position = pos
		}
	}
	return m.columnsIn(projectID), nil
}

func (m *memoryRepo) Backlog(ctx context.Context) ([]Item, error) {
	m.backlogCalls.Add(1)
	return m.backlogForScope(ctx, 0)
}

func (m *memoryRepo) BacklogForProject(ctx context.Context, projectID int64) ([]Item, error) {
	m.backlogCalls.Add(1)
	if projectID <= 0 || !m.projectExists(projectID) {
		return nil, ErrProject
	}
	return m.backlogForScope(ctx, projectID)
}

func (m *memoryRepo) backlogForScope(ctx context.Context, itemProjectID int64) ([]Item, error) {
	active := m.resolvedActive(ctx)
	scope, err := resolveItemListScope(active, itemProjectID, m.usableProjects(ctx))
	if err != nil {
		return nil, err
	}
	cards := []Item{}
	for _, c := range m.cards {
		if m.living(c) && m.cardProjectID(c) == scope {
			cards = append(cards, boardListShaped(c))
		}
	}
	slices.SortFunc(cards, func(a, b Item) int {
		if c := cmp.Compare(a.BacklogPosition, b.BacklogPosition); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return cards, nil
}

func (m *memoryRepo) projectExists(id int64) bool {
	for _, p := range m.projects {
		if p.ID == id {
			return true
		}
	}
	return false
}

// BacklogOrder mirrors MySQLRepository.BacklogOrder: id and ACL columns only, in backlog order.
func (m *memoryRepo) BacklogOrder(ctx context.Context) ([]Item, error) {
	m.backlogOrderCalls.Add(1)
	cards, err := m.backlogForScope(ctx, 0)
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(cards))
	for i, c := range cards {
		out[i] = Item{ID: c.ID, ProjectID: m.cardProjectID(c), ViewAccess: c.ViewAccess, EditAccess: c.EditAccess, CreatedByUserID: c.CreatedByUserID}
	}
	return out, nil
}

// ReorderBacklog validates the whole set first (nothing is written on a mismatch) and returns only the cards
// whose position changed, ascending by new position. It never calls m.Backlog so call counters stay clean.
func (m *memoryRepo) ReorderBacklog(ctx context.Context, cardIDs []int64) ([]Item, error) {
	if err := validateBacklogOrder(cardIDs); err != nil {
		return nil, err
	}
	active := m.resolvedActive(ctx)
	living := 0
	for _, c := range m.cards {
		if m.living(c) && m.cardProjectID(c) == active {
			living++
		}
	}
	if len(cardIDs) != living {
		return nil, ErrBacklogMismatch
	}
	for _, id := range cardIDs {
		c, ok := m.cards[id]
		if !ok || !m.living(c) || m.cardProjectID(c) != active {
			return nil, ErrBacklogMismatch
		}
	}
	changed := []Item{}
	for i, id := range cardIDs {
		c := m.cards[id]
		if c.BacklogPosition == i {
			continue
		}
		c.BacklogPosition = i
		m.cards[id] = c
		changed = append(changed, boardListShaped(c))
	}
	return changed, nil
}

// withProjectAccess mirrors MySQLRepository.withProjectAccess.
func (m *memoryRepo) withProjectAccess(u User) User {
	ids := m.members[u.ID]
	if m.members == nil {
		for _, p := range m.projects {
			ids = append(ids, p.ID)
		}
	}
	if u.Role == RoleAdmin {
		ids = nil
		for _, p := range m.projects {
			if m.madeByTrial(p) {
				ids = append(ids, p.ID)
			}
		}
		u.trialProjects = someProjects(ids).ids
		return u
	}
	u.memberOf = someProjects(ids)
	return u
}

// memberIDs materialises members, so that a change to them has something to change.
func (m *memoryRepo) memberIDs() map[int64][]int64 {
	if m.members == nil {
		m.members = map[int64][]int64{}
		for _, u := range m.users {
			for _, p := range m.projects {
				m.members[u.ID] = append(m.members[u.ID], p.ID)
			}
		}
	}
	return m.members
}

func (m *memoryRepo) ListProjectMembers(_ context.Context, projectID int64) ([]User, error) {
	members := m.memberIDs()
	return slices.DeleteFunc(slices.Clone(m.users), func(u User) bool { return !slices.Contains(members[u.ID], projectID) }), nil
}

func (m *memoryRepo) AddProjectMember(_ context.Context, projectID, userID int64) (bool, error) {
	if !m.validProject(projectID) || !slices.ContainsFunc(m.users, func(u User) bool { return u.ID == userID && u.Trial == nil }) {
		return false, ErrNotFound
	}
	m.deleteInvitationsOf(projectID, userID)
	members := m.memberIDs()
	if slices.Contains(members[userID], projectID) {
		return false, nil
	}
	members[userID] = append(members[userID], projectID)
	delete(m.hiddenProjects, viewKey{userID, projectID})
	return true, nil
}

func (m *memoryRepo) ListHiddenProjectIDs(ctx context.Context) ([]int64, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	var ids []int64
	for key := range m.hiddenProjects {
		if key.userID == user.ID {
			ids = append(ids, key.projectID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (m *memoryRepo) SetProjectHidden(ctx context.Context, projectID int64, hidden bool) error {
	user, ok := CurrentUser(ctx)
	if !ok {
		return errViewSettingsUser
	}
	if !m.usableProject(ctx, projectID) {
		return ErrNotFound
	}
	if !hidden {
		delete(m.hiddenProjects, viewKey{user.ID, projectID})
		return nil
	}
	if m.hiddenProjects == nil {
		m.hiddenProjects = map[viewKey]bool{}
	}
	m.hiddenProjects[viewKey{user.ID, projectID}] = true
	return nil
}

func (m *memoryRepo) GetProjectTechDoc(ctx context.Context, projectID int64) (ProjectTechDoc, error) {
	if !m.usableProject(ctx, projectID) {
		return ProjectTechDoc{}, ErrNotFound
	}
	return m.techDocs[projectID], nil
}

func (m *memoryRepo) PutProjectTechDoc(ctx context.Context, projectID int64, d ProjectTechDoc) (ProjectTechDoc, error) {
	current, err := m.GetProjectTechDoc(ctx, projectID)
	if err != nil {
		return ProjectTechDoc{}, err
	}
	if current.Version != d.Version {
		return current, ErrTechDocConflict
	}
	now := time.Now().UTC()
	d.Version++
	d.UpdatedAt = &now
	if m.techDocs == nil {
		m.techDocs = map[int64]ProjectTechDoc{}
	}
	m.techDocs[projectID] = d
	return d, nil
}

func (m *memoryRepo) RemoveProjectMember(_ context.Context, projectID, userID int64) error {
	members := m.memberIDs()
	i := slices.Index(members[userID], projectID)
	if i < 0 {
		return ErrNotFound
	}
	m.deleteInvitationsOf(projectID, userID)
	members[userID] = slices.Delete(members[userID], i, i+1)
	return nil
}

func (m *memoryRepo) ListCoMembers(_ context.Context, userID int64) ([]User, error) {
	members := m.memberIDs()
	return slices.DeleteFunc(slices.Clone(m.users), func(u User) bool {
		return u.ID == userID || !slices.ContainsFunc(members[u.ID], func(id int64) bool { return slices.Contains(members[userID], id) })
	}), nil
}

func (m *memoryRepo) usableProject(ctx context.Context, id int64) bool {
	return projectAccessFrom(ctx).allows(id) && m.validProject(id)
}

func (m *memoryRepo) usableProjects(ctx context.Context) []Project {
	return projectAccessFrom(ctx).filter(m.projects)
}

func (m *memoryRepo) ListProjects(ctx context.Context) ([]Project, error) {
	out := m.usableProjects(ctx)
	slices.SortFunc(out, func(a, b Project) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if out == nil {
		out = []Project{}
	}
	return out, nil
}

func (m *memoryRepo) ProjectExists(ctx context.Context, id int64) (bool, error) {
	return m.usableProject(ctx, id), nil
}
func (m *memoryRepo) CreateProject(ctx context.Context, name string) (Project, error) {
	name, err := normalizeProjectName(name)
	if err != nil {
		return Project{}, err
	}
	creator, hasCreator := CurrentUser(ctx)
	maxPos, created := -1, 0
	for _, p := range m.projects {
		if p.Position > maxPos {
			maxPos = p.Position
		}
		if p.createdBy(creator.ID) {
			created++
		}
	}
	if hasCreator {
		if err := checkProjectLimit(creator, created); err != nil {
			return Project{}, err
		}
	}
	now := time.Now().UTC()
	id := m.nextProject
	if id <= 0 {
		id = 1
	}
	m.nextProject = id + 1
	p := Project{
		ID: id, Name: name, Position: maxPos + 1,
		RoadmapView: RoadmapViewMembers, RoadmapEdit: RoadmapEditMembers,
		CreatedAt: now, UpdatedAt: now,
	}
	m.projects = append(m.projects, p)
	if u, ok := CurrentUser(ctx); ok {
		m.projects[len(m.projects)-1].CreatedByUserID = &u.ID
		p.CreatedByUserID = &u.ID
		if m.members != nil {
			m.members[u.ID] = append(m.members[u.ID], id)
		}
	}
	return p, nil
}

func (m *memoryRepo) GetProject(ctx context.Context, id int64) (Project, error) {
	if m.getProjectFail != nil {
		return Project{}, m.getProjectFail
	}
	for _, p := range m.usableProjects(ctx) {
		if p.ID == id {
			return p, nil
		}
	}
	return Project{}, ErrNotFound
}

func (m *memoryRepo) GetProjectDrawMyMapEmbedURL(ctx context.Context, id int64) (*string, error) {
	if m.getDrawMyMapEmbedFail != nil {
		return nil, m.getDrawMyMapEmbedFail
	}
	if !m.usableProject(ctx, id) {
		return nil, ErrNotFound
	}
	if m.drawMyMapEmbedURLs == nil {
		return nil, nil
	}
	s, ok := m.drawMyMapEmbedURLs[id]
	if !ok {
		return nil, nil
	}
	out := s
	return &out, nil
}

func (m *memoryRepo) PatchProject(ctx context.Context, id int64, patch ProjectPatch) (Project, error) {
	if !m.usableProject(ctx, id) {
		return Project{}, ErrNotFound
	}
	if patch.Empty() {
		return Project{}, ErrProject
	}
	for i, p := range m.projects {
		if p.ID != id {
			continue
		}
		if patch.Name != nil {
			name, err := normalizeProjectName(*patch.Name)
			if err != nil {
				return Project{}, err
			}
			p.Name = name
		}
		if patch.Platforms != nil {
			names, ok := normalizeProjectPlatforms(patch.Platforms)
			if !ok {
				return Project{}, ErrProjectPlatforms
			}
			p.Platforms = names
		}
		if patch.RoadmapView != nil {
			v, ok := NormalizeRoadmapView(*patch.RoadmapView)
			if !ok {
				return Project{}, ErrProject
			}
			p.RoadmapView = v
		}
		if patch.RoadmapEdit != nil {
			e, ok := NormalizeRoadmapEdit(*patch.RoadmapEdit)
			if !ok {
				return Project{}, ErrProject
			}
			p.RoadmapEdit = e
		}
		if patch.DrawMyMapEmbedURL != nil {
			if m.drawMyMapEmbedURLs == nil {
				m.drawMyMapEmbedURLs = map[int64]string{}
			}
			s := strings.TrimSpace(*patch.DrawMyMapEmbedURL)
			if s == "" {
				delete(m.drawMyMapEmbedURLs, id)
			} else {
				m.drawMyMapEmbedURLs[id] = s
			}
		}
		if patch.RepositoryURL != nil {
			s := strings.TrimSpace(*patch.RepositoryURL)
			if s == "" {
				p.RepositoryURL = nil
			} else {
				p.RepositoryURL = &s
			}
		}
		p.UpdatedAt = time.Now().UTC()
		m.projects[i] = p
		return p, nil
	}
	return Project{}, ErrNotFound
}

func (m *memoryRepo) UpdateProject(ctx context.Context, id int64, name string) (Project, error) {
	return m.PatchProject(ctx, id, ProjectPatch{Name: &name})
}
func (m *memoryRepo) DeleteProject(ctx context.Context, id int64) error {
	if !m.usableProject(ctx, id) {
		return ErrNotFound
	}
	var n int
	for _, c := range m.cards {
		if m.cardProjectID(c) == id {
			n++
		}
	}
	others := slices.DeleteFunc(slices.Clone(m.projects), func(p Project) bool { return p.ID == id || m.madeByTrial(p) })
	if n > 0 || len(others) == 0 {
		return ErrProjectConflict
	}
	maps.DeleteFunc(m.userActive, func(_, projectID int64) bool { return projectID == id })
	m.ensureSprints()
	for sid, s := range m.sprints {
		if s.ProjectID == id {
			delete(m.sprints, sid)
			delete(m.sprintItems, sid)
		}
	}
	m.labels = slices.DeleteFunc(m.labels, func(l Label) bool { return l.ProjectID == id })
	m.invitations = slices.DeleteFunc(m.invitations, func(i memoryInvitation) bool { return i.projectID == id })
	next := make([]Project, 0, len(m.projects)-1)
	for _, p := range m.projects {
		if p.ID != id {
			next = append(next, p)
		}
	}
	m.projects = next
	m.dropProjectAIMessages(id) // mirrors ON DELETE CASCADE
	m.ensureRoadmap()
	nextEdges := make([]RoadmapNodeEdge, 0, len(m.roadmapEdges))
	for _, e := range m.roadmapEdges {
		fromNode := roadmapNodeByID(m.roadmapNodes, e.FromNodeID)
		if fromNode.ProjectID != id {
			nextEdges = append(nextEdges, e)
		}
	}
	m.roadmapEdges = nextEdges
	nextNodes := make([]RoadmapNodeRecord, 0, len(m.roadmapNodes))
	for _, n := range m.roadmapNodes {
		if n.ProjectID != id {
			nextNodes = append(nextNodes, n)
			continue
		}
		delete(m.roadmapNodeItems, n.ID)
	}
	m.roadmapNodes = nextNodes
	return nil
}
func (m *memoryRepo) ReorderProjects(ctx context.Context, projectIDs []int64) ([]Project, error) {
	if err := validateProjectOrder(projectIDs); err != nil {
		return nil, err
	}
	existing, _ := m.ListProjects(withProjectAccess(ctx, allProjects()))
	order, ok := mergeProjectOrder(existing, projectIDs, projectAccessFrom(ctx))
	if !ok {
		return nil, ErrProjectMismatch
	}
	byID := make(map[int64]Project, len(m.projects))
	for _, p := range m.projects {
		byID[p.ID] = p
	}
	now := time.Now().UTC()
	next := make([]Project, 0, len(order))
	for pos, id := range order {
		p := byID[id]
		p.Position = pos
		p.UpdatedAt = now
		next = append(next, p)
	}
	m.projects = next
	out, err := m.ListProjects(ctx)
	return out, err
}
func request(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	return requestWithCookie(h, method, path, body, HandlerTestSessionID)
}

func requestAnon(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	return requestWithCookie(h, method, path, body, "")
}

func requestScheduler(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(SchedulerTokenHeader, HandlerTestSchedulerToken)
	h.ServeHTTP(w, r)
	return w
}

func requestWithCookie(h http.Handler, method, path, body, sessionID string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if sessionID != "" {
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: sessionID})
	}
	h.ServeHTTP(w, r)
	return w
}

func requestWithBasic(h http.Handler, method, path, body, user, pass string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetBasicAuth(user, pass)
	h.ServeHTTP(w, r)
	return w
}

func TestValidation(t *testing.T) {
	cases := []struct {
		name, method, path, body string
		status                   int
	}{
		{"blank title", "POST", "/api/items", `{"title":"　 ","columnId":1}`, 400},
		{"long title", "POST", "/api/items", `{"title":"` + strings.Repeat("あ", 201) + `","columnId":1}`, 400},
		{"unknown column", "POST", "/api/items", `{"title":"学習","columnId":99}`, 400},
		{"blank column", "POST", "/api/columns", `{"name":" "}`, 400},
		{"duplicate column", "POST", "/api/columns", `{"name":"Todo"}`, 409},
		{"missing card", "GET", "/api/items/999", "", 404},
		{"unknown field", "POST", "/api/items", `{"title":"x","columnId":1,"oops":true}`, 400},
		{"multiple JSON", "POST", "/api/columns", `{"name":"Review"} {}`, 400},
		{"bad id", "GET", "/api/items/no", "", 400},
		{"empty patch", "PATCH", "/api/items/1", `{}`, 400},
		{"null patch", "PATCH", "/api/items/1", `{"title":null}`, 400},
		{"related bad kind", "PATCH", "/api/items/1", `{"relatedItems":[{"kind":"file","url":"https://a.com"}]}`, 400},
		{"related null", "PATCH", "/api/items/1", `{"relatedItems":null}`, 400},
		{"related ftp", "PATCH", "/api/items/1", `{"relatedItems":[{"kind":"url","url":"ftp://a.com"}]}`, 400},
		{"related label control", "PATCH", "/api/items/1", `{"relatedItems":[{"kind":"url","url":"https://a.com","label":"a\nb"}]}`, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fresh()
			if tc.method == "PATCH" && strings.Contains(tc.path, "/api/items/1") {
				if _, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "seed", Description: ""}); err != nil {
					t.Fatal(err)
				}
			}
			w := request(NewHandler(m), tc.method, tc.path, tc.body)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
		})
	}
}
func TestCardLifecycleAndPartialUpdate(t *testing.T) {
	h := NewHandler(fresh())
	w := request(h, "POST", "/api/items", `{"title":" 日本語の学習 ","description":"AngularとGo","columnId":1}`)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	var c Item
	json.Unmarshal(w.Body.Bytes(), &c)
	if c.Title != "日本語の学習" {
		t.Fatal(c)
	}
	w = request(h, "PATCH", "/api/items/1", `{"columnId":2,"assignee":"Claude"}`)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	json.Unmarshal(w.Body.Bytes(), &c)
	if c.ColumnID != 2 || c.Title != "日本語の学習" || c.Description != "AngularとGo" {
		t.Fatal(c)
	}
	w = request(h, "PATCH", "/api/items/1", `{"columnId":99}`)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
	w = request(h, "GET", "/api/board", "")
	var b Board
	json.Unmarshal(w.Body.Bytes(), &b)
	if w.Code != 200 || len(b.Items) != 1 || b.Items[0].ColumnID != 2 {
		t.Fatal(w.Body)
	}
	if w = request(h, "DELETE", "/api/items/1", ""); w.Code != 204 {
		t.Fatal(w.Code)
	}
	if w = request(h, "GET", "/api/items/1", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w = request(h, "POST", "/api/columns", `{"name":" レビュー "}`); w.Code != 201 {
		t.Fatal(w.Body)
	}
}

func TestUnicodeValidationBoundaries(t *testing.T) {
	h := NewHandler(fresh())
	payload := `{"columnId":1,"title":"` + strings.Repeat("🧪", 200) + `","description":"` + strings.Repeat("あ", 10000) + `"}`
	if w := request(h, "POST", "/api/items", payload); w.Code != 201 {
		t.Fatalf("Unicode boundary: %d %s", w.Code, w.Body)
	}
	payload = `{"columnId":1,"title":"学習","description":"` + strings.Repeat(" ", 10001) + `"}`
	if w := request(h, "POST", "/api/items", payload); w.Code != 400 {
		t.Fatalf("description overflow: %d", w.Code)
	}
	if w := request(h, "POST", "/api/columns", `{"name":"`+strings.Repeat("列", 60)+`"}`); w.Code != 201 {
		t.Fatalf("column boundary: %d", w.Code)
	}
	if w := request(h, "POST", "/api/columns", `{"name":"`+strings.Repeat("列", 61)+`"}`); w.Code != 400 {
		t.Fatalf("column overflow: %d", w.Code)
	}
}

func (m *memoryRepo) GetItemByNumber(_ context.Context, number, projectID int64) (Item, error) {
	m.getItemByNumberCalls.Add(1)
	for _, card := range m.cards {
		if m.living(card) && card.Number == number && m.cardProjectID(card) == projectID {
			return card, nil
		}
	}
	return Item{}, ErrNotFound
}

func (m *memoryRepo) GetItemACLByNumber(ctx context.Context, number, projectID int64) (Item, error) {
	card, err := m.GetItemByNumber(ctx, number, projectID)
	if err != nil {
		return Item{}, err
	}
	return Item{
		ID:              card.ID,
		Number:          card.Number,
		ProjectID:       m.cardProjectID(card),
		ViewAccess:      card.ViewAccess,
		EditAccess:      card.EditAccess,
		CreatedByUserID: card.CreatedByUserID,
	}, nil
}

func (m *memoryRepo) UserCanResolvePRURL(ctx context.Context, user *User, prURL string) (bool, error) {
	u := strings.TrimSpace(prURL)
	out, err := m.UserCanResolvePRURLs(ctx, user, []string{u})
	if err != nil {
		return false, err
	}
	return out[u], nil
}

func (m *memoryRepo) UserCanResolvePRURLs(_ context.Context, user *User, urls []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if user == nil || user.Disabled {
		return out, nil
	}
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" || !validPRURL(u) {
			continue
		}
		out[u] = false
		for _, card := range m.cards {
			if !m.living(card) {
				continue
			}
			linked := false
			for _, pu := range card.PRURLs {
				if pu == u {
					linked = true
					break
				}
			}
			if !linked {
				for _, eu := range m.evidenceURLs[card.ID] {
					if eu == u {
						linked = true
						break
					}
				}
			}
			if !linked {
				continue
			}
			st := aclStateFromItem(card)
			if acl, ok := m.aclEntries[card.ID]; ok {
				st.ViewUserIDs = acl.ViewUserIDs
				st.EditUserIDs = acl.EditUserIDs
			}
			if CanView(st, user) {
				out[u] = true
				break
			}
		}
	}
	return out, nil
}

func (m *memoryRepo) GetDeletedItem(_ context.Context, id, projectID int64) (Item, error) {
	c, ok := m.cards[id]
	if !ok || m.living(c) || m.cardProjectID(c) != projectID {
		return Item{}, ErrNotFound
	}
	return c, nil
}

func (m *memoryRepo) ListLivingItemsAfter(_ context.Context, afterID int64, limit int) ([]Item, error) {
	if m.listLivingFail != nil {
		return nil, m.listLivingFail
	}
	if limit <= 0 {
		return nil, errors.New("limit must be positive")
	}
	out := []Item{}
	for _, c := range m.cards {
		if m.living(c) && c.ArchivedAt == nil && c.ID > afterID {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Item) int { return cmp.Compare(a.ID, b.ID) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func TestGetItemByNumberProjectDistinguishesDuplicateNumbers(t *testing.T) {
	repo := fresh()
	repo.projects = append(repo.projects, Project{ID: 2, Name: "Other", Position: 1})
	repo.cards[10] = Item{ID: 10, Number: 5, ColumnID: 1, Title: "main five", ProjectID: 1}
	repo.cards[20] = Item{ID: 20, Number: 5, ColumnID: 1, Title: "other five", ProjectID: 2}
	h := NewHandler(repo)
	for _, tc := range []struct {
		query string
		id    int64
		title string
	}{{"?projectId=1", 10, "main five"}, {"?projectId=2", 20, "other five"}} {
		w := request(h, "GET", "/api/items/by-number/5"+tc.query, "")
		var card Item
		_ = json.Unmarshal(w.Body.Bytes(), &card)
		if w.Code != 200 || card.ID != tc.id || card.Title != tc.title {
			t.Fatalf("%s: %d %+v", tc.query, w.Code, card)
		}
	}
}

func TestGetItemByNumber(t *testing.T) {
	repo := fresh()
	repo.cards[18] = Item{ID: 18, ProjectID: 1, Number: 3, ColumnID: 1, Title: "number three"}
	repo.cards[3] = Item{ID: 3, ProjectID: 1, Number: 18, ColumnID: 1, Title: "number eighteen"}
	h := NewHandler(repo)
	for _, tc := range []struct {
		path       string
		id, number int64
	}{{"/api/items/by-number/3", 18, 3}, {"/api/items/by-number/18", 3, 18}, {"/api/items/18", 18, 3}} {
		w := request(h, "GET", tc.path, "")
		var card Item
		_ = json.Unmarshal(w.Body.Bytes(), &card)
		if w.Code != 200 || card.ID != tc.id || card.Number != tc.number {
			t.Fatalf("%s: %d %+v", tc.path, w.Code, card)
		}
	}
	for _, tc := range []struct {
		number string
		status int
	}{{"999", 404}, {"0", 400}, {"-1", 400}, {"abc", 400}, {"9223372036854775808", 400}} {
		w := request(h, "GET", "/api/items/by-number/"+tc.number, "")
		if w.Code != tc.status {
			t.Fatalf("%s: %d", tc.number, w.Code)
		}
	}
}

func (m *memoryRepo) GetColumnByName(_ context.Context, projectID int64, name string) (Column, error) {
	if c, ok := m.columnsIn(projectID).byName(name); ok {
		return c, nil
	}
	return Column{}, ErrColumn
}

func (m *memoryRepo) History(ctx context.Context, number, projectID, before int64) (HistoryPage, error) {
	_, err := m.GetItemByNumber(ctx, number, projectID)
	return HistoryPage{Events: []HistoryEvent{}}, err
}

func (m *memoryRepo) UserInAdminProject(_ context.Context, userID int64) (bool, error) {
	mine := m.memberIDs()[userID]
	return slices.ContainsFunc(m.projects, func(p Project) bool {
		return slices.Contains(mine, p.ID) && !m.memberCreatedProject(p.ID)
	}), nil
}

func (m *memoryRepo) ListCommandTemplates(context.Context) ([]CommandTemplate, error) {
	out := append([]CommandTemplate(nil), m.templates...)
	slices.SortFunc(out, func(a, b CommandTemplate) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	if out == nil {
		out = []CommandTemplate{}
	}
	return out, nil
}

func (m *memoryRepo) CreateCommandTemplate(_ context.Context, in CommandTemplateInput) (CommandTemplate, error) {
	if len(m.templates) >= MaxCommandTemplates {
		return CommandTemplate{}, ErrCommandTemplateLimit
	}
	if m.nextTemplateID < 1 {
		m.nextTemplateID = 1
	}
	maxPos := -1
	for _, item := range m.templates {
		if item.Position > maxPos {
			maxPos = item.Position
		}
	}
	item := CommandTemplate{ID: m.nextTemplateID, Name: in.Name, Template: in.Template, Position: maxPos + 1}
	m.nextTemplateID++
	m.templates = append(m.templates, item)
	return item, nil
}

func (m *memoryRepo) UpdateCommandTemplate(_ context.Context, id int64, p CommandTemplatePatch) (CommandTemplate, error) {
	for i, item := range m.templates {
		if item.ID != id {
			continue
		}
		if p.Name != nil {
			item.Name = *p.Name
		}
		if p.Template != nil {
			item.Template = *p.Template
		}
		m.templates[i] = item
		return item, nil
	}
	return CommandTemplate{}, ErrNotFound
}

func (m *memoryRepo) DeleteCommandTemplate(_ context.Context, id int64) error {
	for i, item := range m.templates {
		if item.ID != id {
			continue
		}
		m.templates = append(m.templates[:i], m.templates[i+1:]...)
		m.defaultTemplateIDs = removeID(m.defaultTemplateIDs, id)
		for cardID, ids := range m.cardTemplateIDs {
			m.cardTemplateIDs[cardID] = removeID(ids, id)
		}
		return nil
	}
	return ErrNotFound
}

func (m *memoryRepo) ListItemTemplatesEnsuringSeeds(ctx context.Context, projectID int64) ([]ItemTemplate, error) {
	if err := m.EnsureItemTemplateSeeds(ctx, projectID); err != nil {
		return nil, err
	}
	return m.ListItemTemplates(ctx, projectID)
}

func (m *memoryRepo) ListItemTemplates(_ context.Context, projectID int64) ([]ItemTemplate, error) {
	out := []ItemTemplate{}
	for _, item := range m.itemTemplates {
		if item.ProjectID == projectID {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b ItemTemplate) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (m *memoryRepo) GetItemTemplate(_ context.Context, projectID, id int64) (ItemTemplate, error) {
	for _, item := range m.itemTemplates {
		if item.ID == id && item.ProjectID == projectID {
			return item, nil
		}
	}
	return ItemTemplate{}, ErrNotFound
}

func (m *memoryRepo) EnsureItemTemplateSeeds(_ context.Context, projectID int64) error {
	if m.itemTemplateSeedFail != nil {
		return m.itemTemplateSeedFail
	}
	if !m.projectExists(projectID) {
		return ErrNotFound
	}
	for _, item := range m.itemTemplates {
		if item.ProjectID == projectID {
			return nil
		}
	}
	if m.nextItemTemplateID < 1 {
		m.nextItemTemplateID = 1
	}
	for i, seed := range defaultItemTemplateSeeds() {
		m.itemTemplates = append(m.itemTemplates, ItemTemplate{
			ID: m.nextItemTemplateID, ProjectID: projectID,
			Name: seed.Name, TitleTemplate: seed.TitleTemplate, DescriptionTemplate: seed.DescriptionTemplate,
			Position: i,
		})
		m.nextItemTemplateID++
	}
	return nil
}

func (m *memoryRepo) CreateItemTemplate(_ context.Context, projectID int64, in ItemTemplateInput) (ItemTemplate, error) {
	if !m.projectExists(projectID) {
		return ItemTemplate{}, ErrNotFound
	}
	if m.nextItemTemplateID < 1 {
		m.nextItemTemplateID = 1
	}
	maxPos := -1
	for _, item := range m.itemTemplates {
		if item.ProjectID == projectID && item.Position > maxPos {
			maxPos = item.Position
		}
	}
	item := ItemTemplate{
		ID: m.nextItemTemplateID, ProjectID: projectID,
		Name: in.Name, TitleTemplate: in.TitleTemplate, DescriptionTemplate: in.DescriptionTemplate,
		Position: maxPos + 1,
	}
	m.nextItemTemplateID++
	m.itemTemplates = append(m.itemTemplates, item)
	return item, nil
}

func (m *memoryRepo) UpdateItemTemplate(_ context.Context, projectID, id int64, p ItemTemplatePatch) (ItemTemplate, error) {
	for i, item := range m.itemTemplates {
		if item.ID != id || item.ProjectID != projectID {
			continue
		}
		if p.Name != nil {
			item.Name = *p.Name
		}
		if p.TitleTemplate != nil {
			item.TitleTemplate = *p.TitleTemplate
		}
		if p.DescriptionTemplate != nil {
			item.DescriptionTemplate = *p.DescriptionTemplate
		}
		m.itemTemplates[i] = item
		return item, nil
	}
	return ItemTemplate{}, ErrNotFound
}

func (m *memoryRepo) DeleteItemTemplate(_ context.Context, projectID, id int64) error {
	for i, item := range m.itemTemplates {
		if item.ID != id || item.ProjectID != projectID {
			continue
		}
		m.itemTemplates = append(m.itemTemplates[:i], m.itemTemplates[i+1:]...)
		return nil
	}
	return ErrNotFound
}

func (m *memoryRepo) ReorderItemTemplates(_ context.Context, projectID int64, ids []int64) ([]ItemTemplate, error) {
	if err := validateItemTemplateOrder(ids); err != nil {
		return nil, err
	}
	if !m.projectExists(projectID) {
		return nil, ErrNotFound
	}
	existing, err := m.ListItemTemplates(context.Background(), projectID)
	if err != nil {
		return nil, err
	}
	if !sameItemTemplateIDSet(existing, ids) {
		return nil, ErrItemTemplateMismatch
	}
	byID := make(map[int64]ItemTemplate, len(existing))
	for _, item := range existing {
		byID[item.ID] = item
	}
	for pos, id := range ids {
		item := byID[id]
		item.Position = pos
		byID[id] = item
		for i, cur := range m.itemTemplates {
			if cur.ID == id && cur.ProjectID == projectID {
				m.itemTemplates[i] = item
				break
			}
		}
	}
	return m.ListItemTemplates(context.Background(), projectID)
}

func removeID(ids []int64, id int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

func (m *memoryRepo) catalogByID(id int64) (CommandTemplate, bool) {
	for _, item := range m.templates {
		if item.ID == id {
			return item, true
		}
	}
	return CommandTemplate{}, false
}

func (m *memoryRepo) validateTemplateIDs(ids []int64) error {
	for _, id := range ids {
		if _, ok := m.catalogByID(id); !ok {
			return ErrUnknownCommandTemplateIDs
		}
	}
	return nil
}

func (m *memoryRepo) ListItemCommandTemplates(_ context.Context, cardID int64) ([]CommandTemplate, error) {
	c, ok := m.cards[cardID]
	if !ok || !m.living(c) {
		return nil, ErrNotFound
	}
	ids := m.cardTemplateIDs[cardID]
	list := []CommandTemplate{}
	for i, id := range ids {
		item, ok := m.catalogByID(id)
		if !ok {
			continue
		}
		item.Position = i
		list = append(list, item)
	}
	return list, nil
}

func (m *memoryRepo) ReplaceItemCommandTemplates(_ context.Context, cardID int64, templateIDs []int64) ([]CommandTemplate, error) {
	c, ok := m.cards[cardID]
	if !ok || !m.living(c) {
		return nil, ErrNotFound
	}
	ids := dedupeTemplateIDs(templateIDs)
	if err := m.validateTemplateIDs(ids); err != nil {
		return nil, err
	}
	m.cardTemplateIDs[cardID] = append([]int64(nil), ids...)
	return m.ListItemCommandTemplates(context.Background(), cardID)
}

func (m *memoryRepo) ListCommandTemplateDefaults(context.Context) ([]int64, error) {
	if m.defaultTemplateIDs == nil {
		return []int64{}, nil
	}
	return append([]int64(nil), m.defaultTemplateIDs...), nil
}

func (m *memoryRepo) ReplaceCommandTemplateDefaults(_ context.Context, templateIDs []int64) ([]int64, error) {
	ids := dedupeTemplateIDs(templateIDs)
	if err := m.validateTemplateIDs(ids); err != nil {
		return nil, err
	}
	m.defaultTemplateIDs = append([]int64(nil), ids...)
	return append([]int64(nil), ids...), nil
}

func (m *memoryRepo) ApplyCommandTemplatesToAllItems(_ context.Context, templateIDs []int64) error {
	ids := dedupeTemplateIDs(templateIDs)
	if err := m.validateTemplateIDs(ids); err != nil {
		return err
	}
	for cardID, c := range m.cards {
		if !m.living(c) || c.ArchivedAt != nil {
			continue
		}
		m.cardTemplateIDs[cardID] = append([]int64(nil), ids...)
	}
	return nil
}

// viewKey names what one user keeps for one project.
type viewKey struct{ userID, projectID int64 }

func (m *memoryRepo) normalizeFilters(in WorkspaceListFilters, projectID int64) WorkspaceListFilters {
	cols, labels := map[int64]struct{}{}, map[int64]struct{}{}
	for _, c := range m.columnsIn(projectID) {
		cols[c.ID] = struct{}{}
	}
	for _, l := range m.labels {
		if l.ProjectID == projectID {
			labels[l.ID] = struct{}{}
		}
	}
	return WorkspaceListFilters{
		Board:   normalizeListFilter(cloneListFilter(in.Board), cols, labels),
		Backlog: normalizeListFilter(cloneListFilter(in.Backlog), cols, labels),
	}
}

func (m *memoryRepo) GetListFilter(ctx context.Context, projectID int64) (WorkspaceListFilters, error) {
	if projectID == 0 {
		return emptyWorkspaceListFilters(), nil
	}
	user, _ := CurrentUser(ctx)
	saved, ok := m.listFilters[viewKey{user.ID, projectID}]
	if !ok {
		return defaultWorkspaceListFilters(m.columnsIn(projectID)), nil
	}
	return m.normalizeFilters(saved, projectID), nil
}

func (m *memoryRepo) PutListFilter(ctx context.Context, projectID int64, in WorkspaceListFilters) (WorkspaceListFilters, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return WorkspaceListFilters{}, errViewSettingsUser
	}
	if m.listFilters == nil {
		m.listFilters = map[viewKey]WorkspaceListFilters{}
	}
	out := m.normalizeFilters(in, projectID)
	m.listFilters[viewKey{user.ID, projectID}] = m.normalizeFilters(out, projectID)
	return out, nil
}

func (m *memoryRepo) GetHeaderMenu(ctx context.Context, projectID int64) (WorkspaceHeaderMenu, error) {
	user, _ := CurrentUser(ctx)
	saved, ok := m.headerMenus[viewKey{user.ID, projectID}]
	if !ok {
		return emptyWorkspaceHeaderMenu(), nil
	}
	return cloneWorkspaceHeaderMenu(saved), nil
}

func (m *memoryRepo) PutHeaderMenu(ctx context.Context, projectID int64, in WorkspaceHeaderMenu) (WorkspaceHeaderMenu, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return WorkspaceHeaderMenu{}, errViewSettingsUser
	}
	if m.headerMenus == nil {
		m.headerMenus = map[viewKey]WorkspaceHeaderMenu{}
	}
	out := WorkspaceHeaderMenu{
		Board:      normalizePageHeaderMenuPut(in.Board),
		Backlog:    normalizePageHeaderMenuPut(in.Backlog),
		ItemDetail: normalizePageHeaderMenuPut(in.ItemDetail),
	}
	m.headerMenus[viewKey{user.ID, projectID}] = cloneWorkspaceHeaderMenu(out)
	return out, nil
}

func (m *memoryRepo) ListComments(ctx context.Context, itemID int64) ([]Comment, error) {
	page, err := m.ListCommentsPage(ctx, itemID, 0)
	if err != nil {
		return nil, err
	}
	return page.Comments, nil
}

func (m *memoryRepo) ListCommentsPage(_ context.Context, itemID int64, before int64) (CommentPage, error) {
	out := make([]Comment, 0)
	for _, c := range m.comments {
		if c.ItemID == itemID {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Comment) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return -c // DESC
		}
		return -cmp.Compare(a.ID, b.ID)
	})
	if before > 0 {
		var pivot *Comment
		for i := range out {
			if out[i].ID == before {
				pivot = &out[i]
				break
			}
		}
		if pivot == nil {
			return CommentPage{}, errCommentListBefore
		}
		filtered := out[:0]
		for _, c := range out {
			if c.CreatedAt.Before(pivot.CreatedAt) || (c.CreatedAt.Equal(pivot.CreatedAt) && c.ID < pivot.ID) {
				filtered = append(filtered, c)
			}
		}
		out = filtered
	}
	page := CommentPage{Comments: []Comment{}}
	if len(out) > commentListPageSize {
		out = out[:commentListPageSize]
		page.NextBefore = out[len(out)-1].ID
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	page.Comments = out
	return page, nil
}

func (m *memoryRepo) GetComment(_ context.Context, itemID, commentID int64) (Comment, error) {
	c, ok := m.comments[commentID]
	if !ok || c.ItemID != itemID {
		return Comment{}, ErrNotFound
	}
	return c, nil
}

func (m *memoryRepo) CreateComment(_ context.Context, itemID int64, author, body string, createdByUserID int64) (Comment, error) {
	c0, ok := m.cards[itemID]
	if !ok || !m.living(c0) {
		return Comment{}, ErrNotFound
	}
	now := time.Now().UTC()
	id := m.nextCommentID
	m.nextCommentID++
	uid := createdByUserID
	c := Comment{ID: id, ItemID: itemID, Author: author, Body: body, CreatedByUserID: &uid, CreatedAt: now, UpdatedAt: now}
	m.comments[id] = c
	return c, nil
}

func (m *memoryRepo) UpdateComment(_ context.Context, itemID, commentID int64, body *string) (Comment, error) {
	c, ok := m.comments[commentID]
	if !ok || c.ItemID != itemID {
		return Comment{}, ErrNotFound
	}
	if body != nil {
		c.Body = *body
	}
	c.UpdatedAt = time.Now().UTC()
	m.comments[commentID] = c
	return c, nil
}

func (m *memoryRepo) DeleteComment(_ context.Context, itemID, commentID int64) error {
	c, ok := m.comments[commentID]
	if !ok || c.ItemID != itemID {
		return ErrNotFound
	}
	delete(m.comments, commentID)
	return nil
}

func (m *memoryRepo) ListAIMessages(_ context.Context, itemID int64) ([]AIMessage, error) {
	out := make([]AIMessage, 0)
	for _, msg := range m.aiMessages {
		if msg.ItemID == itemID {
			out = append(out, msg)
		}
	}
	slices.SortFunc(out, func(a, b AIMessage) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (m *memoryRepo) AppendAITurn(_ context.Context, itemID int64, userBody, assistantBody string, inTok, outTok int64) error {
	c0, ok := m.cards[itemID]
	if !ok || !m.living(c0) {
		return ErrNotFound
	}
	existing, _ := m.ListAIMessages(context.Background(), itemID)
	overflow := len(existing) + 2 - maxAIChatStoredMessages
	if overflow > 0 {
		for i := 0; i < overflow; i++ {
			delete(m.aiMessages, existing[i].ID)
		}
	}
	now := time.Now().UTC()
	uid := m.nextAIMessageID
	m.nextAIMessageID++
	m.aiMessages[uid] = AIMessage{ID: uid, ItemID: itemID, Role: AIRoleUser, Body: userBody, CreatedAt: now}
	aid := m.nextAIMessageID
	m.nextAIMessageID++
	// Equal timestamps use insertion IDs, even when consecutive turns share a clock tick.
	asst := AIMessage{ID: aid, ItemID: itemID, Role: AIRoleAssistant, Body: assistantBody, CreatedAt: now}
	if inTok > 0 {
		v := int(inTok)
		asst.InputTokens = &v
	}
	if outTok > 0 {
		v := int(outTok)
		asst.OutputTokens = &v
	}
	m.aiMessages[aid] = asst
	return nil
}

func (m *memoryRepo) ClearAIMessages(_ context.Context, itemID int64) error {
	for id, msg := range m.aiMessages {
		if msg.ItemID == itemID {
			delete(m.aiMessages, id)
		}
	}
	return nil
}

func (m *memoryRepo) AddAIUsage(_ context.Context, requests, inTok, outTok int64) error {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	m.aiUsage.RequestCount += requests
	m.aiUsage.InputTokens += inTok
	m.aiUsage.OutputTokens += outTok
	return nil
}

func (m *memoryRepo) GetAIUsage(context.Context) (AIUsage, error) {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	out := m.aiUsage
	if m.aiUsage.LimitTokens != nil {
		v := *m.aiUsage.LimitTokens
		out.LimitTokens = &v
	}
	return out, nil
}

type aiDailyKey struct {
	user int64
	kind AIDailyKind
}

type aiDailyRow struct {
	day  string
	used int
}

func (m *memoryRepo) ReserveAIDailyUse(_ context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error) {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if m.aiDailyErr != nil {
		return false, m.aiDailyErr
	}
	key := aiDailyKey{userID, kind}
	row := m.aiDaily[key]
	if row.day < day {
		row = aiDailyRow{day: day}
	}
	if row.used >= limit {
		return false, nil
	}
	row.used++
	if m.aiDaily == nil {
		m.aiDaily = map[aiDailyKey]aiDailyRow{}
	}
	m.aiDaily[key] = row
	return true, nil
}

func (m *memoryRepo) ReleaseAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string) error {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.aiDailyErr != nil {
		return m.aiDailyErr
	}
	key := aiDailyKey{userID, kind}
	if row := m.aiDaily[key]; row.day == day && row.used > 0 {
		row.used--
		m.aiDaily[key] = row
	}
	return nil
}

func (m *memoryRepo) AIDailyUses(_ context.Context, userID int64, day string) (map[AIDailyKind]int, error) {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if m.aiDailyErr != nil {
		return nil, m.aiDailyErr
	}
	uses := map[AIDailyKind]int{}
	for key, row := range m.aiDaily {
		if key.user == userID && row.day >= day {
			uses[key.kind] = row.used
		}
	}
	return uses, nil
}

func (m *memoryRepo) ReserveSharedAIUse(_ context.Context, day string, limit int) (int, bool, error) {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if m.aiSharedErr != nil {
		return 0, false, m.aiSharedErr
	}
	row := m.aiShared
	if row.day < day {
		row = aiDailyRow{day: day}
	}
	if row.used >= limit {
		return 0, false, nil
	}
	row.used++
	m.aiShared = row
	return row.used, true, nil
}

func (m *memoryRepo) ReleaseSharedAIUse(ctx context.Context, day string) error {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.aiSharedErr != nil {
		return m.aiSharedErr
	}
	if m.aiShared.day == day && m.aiShared.used > 0 {
		m.aiShared.used--
	}
	return nil
}

func (m *memoryRepo) SharedAIUses(_ context.Context, day string) (int, error) {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if m.aiSharedErr != nil || m.aiShared.day < day {
		return 0, m.aiSharedErr
	}
	return m.aiShared.used, nil
}

func (m *memoryRepo) HiddenChatModels(_ context.Context, id int64) ([]ChatModelID, error) {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	return m.hiddenChatModels[id], nil
}

func (m *memoryRepo) SetHiddenChatModels(_ context.Context, id int64, hidden []ChatModelID) error {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if m.hiddenChatModels == nil {
		m.hiddenChatModels = make(map[int64][]ChatModelID)
	}
	m.hiddenChatModels[id] = append([]ChatModelID(nil), hidden...)
	return nil
}

func (m *memoryRepo) SetAICreditLimit(_ context.Context, limit *int64) error {
	m.aiUsageMu.Lock()
	defer m.aiUsageMu.Unlock()
	if limit != nil && *limit < 0 {
		return fmt.Errorf("negative limit")
	}
	if limit == nil {
		m.aiUsage.LimitTokens = nil
		return nil
	}
	v := *limit
	m.aiUsage.LimitTokens = &v
	return nil
}

// projectId を省略した番号指定の API は、アクティブなプロジェクトを調べるためにボード全件を読まない。
func TestByNumberWithoutProjectIDDoesNotReadWholeBoard(t *testing.T) {
	repo := fresh()
	repo.cards[18] = Item{ID: 18, ProjectID: 1, Number: 3, ColumnID: 1, Title: "number three"}
	h := NewHandler(repo)
	boardBefore := repo.boardCalls.Load()
	w := request(h, "GET", "/api/items/by-number/3", "")
	if w.Code != 200 {
		t.Fatalf("status=%d %s", w.Code, w.Body)
	}
	if repo.activeIDCalls.Load() == 0 {
		t.Fatal("ActiveProjectID was not used to resolve the active project")
	}
	if got := repo.boardCalls.Load() - boardBefore; got != 0 {
		t.Fatalf("Board was read %d times", got)
	}
}

func TestListResponsesTrimDescriptionAndDropSolution(t *testing.T) {
	long := strings.Repeat("あ", listDescriptionRunes+50)
	repo := fresh()
	repo.cards[18] = Item{ID: 18, ProjectID: 1, Number: 3, ColumnID: 1, Title: "long", Description: long, Solution: "sol", BacklogPosition: 5}
	h := NewHandler(repo)

	wBoard := request(h, "GET", "/api/board", "")
	if wBoard.Code != 200 {
		t.Fatalf("board status=%d %s", wBoard.Code, wBoard.Body)
	}
	rawBoard := wBoard.Body.String()
	for _, key := range []string{`"solution"`, `"prUrls"`, `"relatedItems"`, `"prTitles"`, `"closeReason"`} {
		if strings.Contains(rawBoard, key) {
			t.Fatalf("board JSON still has empty-field key %s: %s", key, rawBoard)
		}
	}
	var boardResp struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(wBoard.Body.Bytes(), &boardResp); err != nil {
		t.Fatal(err)
	}
	var boardItem *Item
	for i := range boardResp.Items {
		if boardResp.Items[i].ID == 18 {
			boardItem = &boardResp.Items[i]
		}
	}
	if boardItem == nil {
		t.Fatal("board: item 18 missing")
	}
	if n := len([]rune(boardItem.Description)); n != boardListDescriptionRunes {
		t.Fatalf("board: description runes=%d want=%d", n, boardListDescriptionRunes)
	}

	wBacklog := request(h, "GET", "/api/backlog", "")
	if wBacklog.Code != 200 {
		t.Fatalf("backlog status=%d %s", wBacklog.Code, wBacklog.Body)
	}
	var backlogResp struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(wBacklog.Body.Bytes(), &backlogResp); err != nil {
		t.Fatal(err)
	}
	var backlogItem *Item
	for i := range backlogResp.Items {
		if backlogResp.Items[i].ID == 18 {
			backlogItem = &backlogResp.Items[i]
		}
	}
	if backlogItem == nil {
		t.Fatal("backlog: item 18 missing")
	}
	if n := len([]rune(backlogItem.Description)); n != boardListDescriptionRunes {
		t.Fatalf("backlog: description runes=%d want=%d", n, boardListDescriptionRunes)
	}
	rawBacklog := wBacklog.Body.String()
	for _, key := range []string{`"solution"`, `"prUrls"`, `"relatedItems"`, `"prTitles"`, `"closeReason"`} {
		if strings.Contains(rawBacklog, key) {
			t.Fatalf("backlog JSON still has empty-field key %s: %s", key, rawBacklog)
		}
	}

	w := request(h, "GET", "/api/items/by-number/3", "")
	var full Item
	if err := json.Unmarshal(w.Body.Bytes(), &full); err != nil {
		t.Fatal(err)
	}
	if full.Description != long || full.Solution != "sol" {
		t.Fatalf("detail is trimmed: desc runes=%d solution=%q", len([]rune(full.Description)), full.Solution)
	}

	wOrder := request(h, "PUT", "/api/backlog/order", `{"itemIds":[18]}`)
	if wOrder.Code != 200 {
		t.Fatalf("reorder: %d %s", wOrder.Code, wOrder.Body)
	}
	rawOrder := wOrder.Body.String()
	if !strings.Contains(rawOrder, `"id":18`) {
		t.Fatalf("reorder response must include the moved card 18 so the shape check is not vacuous: %s", rawOrder)
	}
	for _, key := range []string{`"solution"`, `"prUrls"`, `"relatedItems"`, `"prTitles"`, `"closeReason"`} {
		if strings.Contains(rawOrder, key) {
			t.Fatalf("reorder JSON still has empty-field key %s: %s", key, rawOrder)
		}
	}
}

func TestCardListFieldsDifferFromCardFieldsOnlyInDescriptionAndSolution(t *testing.T) {
	wantList := strings.Replace(cardFields, "c.description, c.solution", fmt.Sprintf("LEFT(c.description, %d), ''", listDescriptionRunes), 1)
	if cardListFields != wantList {
		t.Fatalf("cardListFields drifted from cardFields:\n got=%s\nwant=%s", cardListFields, wantList)
	}
	wantBoard := strings.Replace(cardFields, "c.description, c.solution", fmt.Sprintf("LEFT(c.description, %d), ''", boardListDescriptionRunes), 1)
	if boardCardListFields != wantBoard {
		t.Fatalf("boardCardListFields drifted from cardFields:\n got=%s\nwant=%s", boardCardListFields, wantBoard)
	}
}
