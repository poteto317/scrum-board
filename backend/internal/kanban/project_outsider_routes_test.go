package kanban

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const outsiderSecret = "outsider-secret"

// outsiderCase is one request to a routeProject route. In path and body, {P} is the project, {X} the
// id of a record in it and {N} the number of its item.
type outsiderCase struct {
	path, body string
	upload     bool // send body as an image file
}

// outsiderCases has a request for every routeProject route that names a project or something in one.
// Each succeeds for an admin, so a refusal is about the caller and not about the request.
var outsiderCases = map[string]outsiderCase{
	"DELETE /api/code-line-records/{id}":                                 {path: "/api/code-line-records/{X}?projectId={P}"},
	"DELETE /api/coverage-records/{id}":                                  {path: "/api/coverage-records/{X}?projectId={P}"},
	"DELETE /api/items/by-number/{number}/ai-chat":                       {path: "/api/items/by-number/{N}/ai-chat?projectId={P}"},
	"DELETE /api/items/by-number/{number}/attachments/{id}":              {path: "/api/items/by-number/{N}/attachments/{X}?projectId={P}"},
	"DELETE /api/items/by-number/{number}/comments/{id}":                 {path: "/api/items/by-number/{N}/comments/{X}?projectId={P}"},
	"DELETE /api/items/{id}":                                             {path: "/api/items/{X}"},
	"DELETE /api/labels/{id}":                                            {path: "/api/labels/{X}"},
	"GET /api/labels":                                                    {path: "/api/labels?projectId={P}"},
	"GET /api/header-menu":                                               {path: "/api/header-menu?projectId={P}"},
	"GET /api/list-filter":                                               {path: "/api/list-filter?projectId={P}"},
	"PUT /api/header-menu":                                               {path: "/api/header-menu?projectId={P}", body: `{"board":{"hiddenIds":[]},"backlog":{"hiddenIds":[]},"itemDetail":{"hiddenIds":[]}}`},
	"PUT /api/list-filter":                                               {path: "/api/list-filter?projectId={P}", body: `{"board":{"query":"","statusIds":[],"labelIds":[]},"backlog":{"query":"","statusIds":[],"labelIds":[]}}`},
	"PATCH /api/labels/{id}":                                             {path: "/api/labels/{X}", body: `{"name":"x"}`},
	"POST /api/labels":                                                   {path: "/api/labels?projectId={P}", body: `{"name":"x","color":"#ef4444"}`},
	"DELETE /api/perf-records/{id}":                                      {path: "/api/perf-records/{X}?projectId={P}"},
	"DELETE /api/projects/{id}":                                          {path: "/api/projects/{EMPTY}"},
	"DELETE /api/projects/{id}/ai-chat":                                  {path: "/api/projects/{P}/ai-chat"},
	"DELETE /api/projects/{id}/ai-conversations/{cid}":                   {path: "/api/projects/{P}/ai-conversations/{X}"},
	"DELETE /api/projects/{id}/members/{userId}":                         {path: "/api/projects/{P}/members/3"},
	"DELETE /api/recurring-rules/{id}":                                   {path: "/api/recurring-rules/{X}?projectId={P}"},
	"DELETE /api/sprints/{id}":                                           {path: "/api/sprints/{X}?projectId={P}"},
	"DELETE /api/trash/{id}":                                             {path: "/api/trash/{TRASH}?projectId={P}"},
	"GET /api/archive":                                                   {path: "/api/archive?projectId={P}"},
	"GET /api/backlog":                                                   {path: "/api/backlog?projectId={P}"},
	"GET /api/board":                                                     {path: "/api/board?projectId={P}"},
	"GET /api/code-line-records":                                         {path: "/api/code-line-records?projectId={P}"},
	"GET /api/coverage-records":                                          {path: "/api/coverage-records?projectId={P}"},
	"GET /api/coverage-records/{id}":                                     {path: "/api/coverage-records/{X}?projectId={P}"},
	"GET /api/item-templates":                                            {path: "/api/item-templates?projectId={P}"},
	"GET /api/item-titles":                                               {path: "/api/item-titles?projectId={P}&numbers={N}"},
	"GET /api/items/by-number/{number}":                                  {path: "/api/items/by-number/{N}?projectId={P}"},
	"GET /api/items/by-number/{number}/ai-chat":                          {path: "/api/items/by-number/{N}/ai-chat?projectId={P}"},
	"GET /api/items/by-number/{number}/attachments":                      {path: "/api/items/by-number/{N}/attachments?projectId={P}"},
	"GET /api/items/by-number/{number}/attachments/{id}/content":         {path: "/api/items/by-number/{N}/attachments/{X}/content?projectId={P}"},
	"GET /api/items/by-number/{number}/command-templates":                {path: "/api/items/by-number/{N}/command-templates?projectId={P}"},
	"GET /api/items/by-number/{number}/comments":                         {path: "/api/items/by-number/{N}/comments?projectId={P}"},
	"GET /api/items/by-number/{number}/history":                          {path: "/api/items/by-number/{N}/history?projectId={P}"},
	"GET /api/items/{id}":                                                {path: "/api/items/{X}"},
	"GET /api/perf-records":                                              {path: "/api/perf-records?projectId={P}"},
	"GET /api/perf-records/{id}":                                         {path: "/api/perf-records/{X}?projectId={P}"},
	"GET /api/projects/{id}/ai-chat":                                     {path: "/api/projects/{P}/ai-chat"},
	"GET /api/projects/{id}/invitations":                                 {path: "/api/projects/{P}/invitations"},
	"POST /api/projects/{id}/invitations":                                {path: "/api/projects/{P}/invitations", body: `{"loginName":"nobody"}`},
	"DELETE /api/projects/{id}/invitations/{invitationId}":               {path: "/api/projects/{P}/invitations/{X}"},
	"GET /api/projects/{id}/members":                                     {path: "/api/projects/{P}/members"},
	"GET /api/projects/{id}/ai-chat-images/{iid}/content":                {path: "/api/projects/{P}/ai-chat-images/{X}/content"},
	"GET /api/projects/{id}/ai-conversations":                            {path: "/api/projects/{P}/ai-conversations"},
	"GET /api/projects/{id}/ai-conversations/{cid}":                      {path: "/api/projects/{P}/ai-conversations/{X}"},
	"GET /api/recurring-rules":                                           {path: "/api/recurring-rules?projectId={P}"},
	"GET /api/roadmap-embed":                                             {path: "/api/roadmap-embed?projectId={P}"},
	"GET /api/roadmap-export":                                            {path: "/api/roadmap-export?projectId={P}"},
	"GET /api/sprint-weekly-rules":                                       {path: "/api/sprint-weekly-rules?projectId={P}"},
	"GET /api/sprints":                                                   {path: "/api/sprints?projectId={P}"},
	"GET /api/sprints/{id}":                                              {path: "/api/sprints/{X}?projectId={P}"},
	"GET /api/trash":                                                     {path: "/api/trash?projectId={P}"},
	"GET /api/board/meta":                                                {path: "/api/board/meta?projectId={P}"},
	"POST /api/columns":                                                  {path: "/api/columns?projectId={P}", body: `{"name":"x"}`},
	"PATCH /api/board/settings":                                          {path: "/api/board/settings", body: `{"activeProjectId":{P}}`},
	"PATCH /api/items/by-number/{number}/assignee":                       {path: "/api/items/by-number/{N}/assignee?projectId={P}", body: `{"assignee":"x"}`},
	"PATCH /api/items/by-number/{number}/comments/{id}":                  {path: "/api/items/by-number/{N}/comments/{X}?projectId={P}", body: `{"body":"x"}`},
	"PATCH /api/items/by-number/{number}/status":                         {path: "/api/items/by-number/{N}/status?projectId={P}", body: `{"status":"Doing","assignee":"Claude"}`},
	"PATCH /api/items/{id}":                                              {path: "/api/items/{X}", body: `{"title":"x"}`},
	"PATCH /api/items/{id}/acl":                                          {path: "/api/items/{X}/acl", body: `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[],"editUserIds":[]}`},
	"PATCH /api/projects/{id}":                                           {path: "/api/projects/{P}", body: `{"name":"x"}`},
	"PATCH /api/projects/{id}/ai-proposals/{pid}":                        {path: "/api/projects/{P}/ai-proposals/{X}", body: `{"state":"dismissed"}`},
	"PATCH /api/recurring-rules/{id}":                                    {path: "/api/recurring-rules/{X}?projectId={P}", body: `{"name":"x"}`},
	"PATCH /api/sprint-weekly-rules/{id}":                                {path: "/api/sprint-weekly-rules/{X}?projectId={P}", body: `{"enabled":false}`},
	"PATCH /api/sprints/{id}":                                            {path: "/api/sprints/{X}?projectId={P}", body: `{"name":"x"}`},
	"POST /api/code-line-records":                                        {path: "/api/code-line-records?projectId={P}", body: `{"productLines":1,"testLines":1,"branch":"main"}`},
	"POST /api/coverage-records":                                         {path: "/api/coverage-records?projectId={P}", body: `{"percent":1,"branch":"main"}`},
	"POST /api/item-search":                                              {path: "/api/item-search", body: `{"projectId":{P},"query":"x"}`},
	"POST /api/items":                                                    {path: "/api/items", body: `{"title":"x","columnId":1,"projectId":{P}}`},
	"POST /api/items/by-number/{number}/ai-chat":                         {path: "/api/items/by-number/{N}/ai-chat?projectId={P}", body: `{"message":"x"}`},
	"POST /api/items/by-number/{number}/attachments":                     {path: "/api/items/by-number/{N}/attachments?projectId={P}", upload: true},
	"POST /api/items/by-number/{number}/attachments/from-ai-chat-images": {path: "/api/items/by-number/{N}/attachments/from-ai-chat-images?projectId={P}", body: `{"imageIds":[1]}`},
	"POST /api/items/by-number/{number}/comments":                        {path: "/api/items/by-number/{N}/comments?projectId={P}", body: `{"body":"x"}`},
	"POST /api/items/{id}/restore":                                       {path: "/api/items/{TRASH}/restore?projectId={P}"},
	"POST /api/items/{id}/unarchive":                                     {path: "/api/items/{ARCHIVED}/unarchive?projectId={P}"},
	"POST /api/perf-records":                                             {path: "/api/perf-records?projectId={P}", body: `{"label":"x","samples":[{"path":"/","method":"GET","medianMs":1}]}`},
	"POST /api/projects/{id}/ai-chat":                                    {path: "/api/projects/{P}/ai-chat", body: `{"message":"x"}`},
	"POST /api/projects/{id}/members":                                    {path: "/api/projects/{P}/members", body: `{"loginName":"mem"}`},
	"POST /api/projects/{id}/ai-chat-images":                             {path: "/api/projects/{P}/ai-chat-images", upload: true},
	"POST /api/recurring-rules":                                          {path: "/api/recurring-rules", body: `{"projectId":{P},"name":"n","title":"t","cron":"0 9 * * 1","columnId":1}`},
	"POST /api/sprints":                                                  {path: "/api/sprints", body: `{"projectId":{P},"name":"x","startDate":"2027-01-04","endDate":"2027-01-10"}`},
	"POST /api/sprints/{id}/activate":                                    {path: "/api/sprints/{X}/activate?projectId={P}"},
	"POST /api/sprints/{id}/complete":                                    {path: "/api/sprints/{ACTIVE}/complete?projectId={BUSY}"},
	"POST /api/users/me/api-keys/projects/{projectId}":                   {path: "/api/users/me/api-keys/projects/{P}", body: `{"name":"x"}`},
	"PUT /api/backlog/order":                                             {path: "/api/backlog/order", body: `{"itemIds":[{X},{ARCHIVED}]}`},
	"PUT /api/items/by-number/{number}/command-templates":                {path: "/api/items/by-number/{N}/command-templates?projectId={P}", body: `{"templateIds":[]}`},
	"PUT /api/items/order":                                               {path: "/api/items/order", body: `{"columns":[{"columnId":1,"itemIds":[{X}]}]}`},
	"PUT /api/projects/{id}/hidden":                                      {path: "/api/projects/{P}/hidden", body: `{"hidden":true}`},
	"GET /api/projects/{id}/tech-doc":                                    {path: "/api/projects/{P}/tech-doc"},
	"PUT /api/projects/{id}/tech-doc":                                    {path: "/api/projects/{P}/tech-doc", body: `{"techStack":"x","infrastructure":"","environments":"","notes":"","version":0}`},
	"PUT /api/projects/order":                                            {path: "/api/projects/order", body: `{"projectIds":[1,{P},3,4]}`},
	"PUT /api/sprints/{id}/items":                                        {path: "/api/sprints/{X}/items?projectId={P}", body: `{"itemIds":[{X}]}`},
}

// outsiderUntargeted are the routeProject routes that take no project: the caller sees what the
// caller may see. The value says which test checks that.
var outsiderUntargeted = map[string]string{
	"GET /api/projects":                   "TestOutsiderListsLeakNothing",
	"GET /api/todo-count":                 "TestTodoCount",
	"GET /api/weekly-reports/suggestions": "TestOutsiderListsLeakNothing",
	"POST /api/items/refined":             "TestOutsiderListsLeakNothing",
	"POST /api/pr-titles":                 "TestOutsiderListsLeakNothing",
	"POST /api/projects":                  "TestCreateProjectRecordsCreatorMySQL",
}

const (
	outsiderItem     = 11
	outsiderTrash    = 12
	outsiderArchived = 13

	outsiderActiveSprint = 12

	outsiderPRURL = "https://github.com/o/r/pull/77"
)

// outsiderFixture has project 2 with one record of every kind, all with id outsiderItem where the id
// is ours to choose. User 2 is a member of project 1 only; user 3 is the only member of
// the others: 2, 3 (empty) and 4 (has the running sprint).
// It returns the session of caller: 1, the admin, or 2.
func outsiderFixture(t *testing.T, caller int64) (*memoryRepo, http.Handler, string) {
	t.Helper()
	m := fresh()
	outsider := memberSession(t, m)
	ctx := withUser(t.Context(), m.users[0])
	now := time.Now().UTC()
	m.users = append(m.users, User{ID: 3, LoginName: outsiderSecret, DisplayName: outsiderSecret, Role: RoleMember, PasswordChangedAt: now})
	for id := int64(2); id <= 4; id++ {
		m.projects = append(m.projects, Project{ID: id, Name: outsiderSecret, Position: int(id), RoadmapView: RoadmapViewMembers, RoadmapEdit: RoadmapEditMembers})
	}
	m.nextProject = 5
	m.members = map[int64][]int64{1: {1}, 2: {1}, 3: {2, 3, 4}}
	m.userActive[1] = 2

	m.labels = []Label{{ID: outsiderItem, ProjectID: 2, Name: outsiderSecret, Color: "#ef4444"}}
	m.nextLabelID = outsiderItem + 1

	item := func(id int64, change func(*Item)) {
		it := Item{ID: id, Number: id, ColumnID: 1, ProjectID: 2, Title: outsiderSecret, Description: outsiderSecret,
			ViewAccess: ViewAccessPublic, EditAccess: EditAccessOpen, CreatedAt: now, UpdatedAt: now, PRURLs: []string{outsiderPRURL}, Labels: cloneLabels(m.labels)}
		if change != nil {
			change(&it)
		}
		m.cards[id] = it
	}
	item(outsiderItem, nil)
	item(outsiderTrash, func(it *Item) { it.DeletedAt = &now })
	item(outsiderArchived, func(it *Item) { it.ArchivedAt, it.DoneAt, it.ColumnID = &now, &now, 3 })
	m.next = 14

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	m.nextCommentID = outsiderItem
	_, err := m.CreateComment(ctx, outsiderItem, "x", outsiderSecret, 1)
	must(err)
	must(m.AppendAITurn(ctx, outsiderItem, outsiderSecret, outsiderSecret, 1, 1))
	blobs := NewMemoryBlobStorage()
	seedOutsiderRecords(t, m, ctx, caller, blobs)
	session := HandlerTestSessionID
	if caller == 2 {
		session = outsider
	}
	return m, NewHandler(m, outsiderOptions(blobs)...), session
}

// outsiderState is everything stored except sessions and the audit log, which a refused request may touch.
func outsiderState(m *memoryRepo) map[string]string {
	state := map[string]string{}
	v := reflect.ValueOf(m).Elem()
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		if k := v.Field(i).Kind(); (k == reflect.Map || k == reflect.Slice) && name != "sessions" && name != "securityAuditEvents" {
			state[name] = fmt.Sprintf("%+v", v.Field(i))
		}
	}
	return state
}

// outsiderTargets fills in the records of the fixture; itemNumber is the number of outsiderItem.
func outsiderTargets(itemNumber int64) *strings.Replacer {
	return strings.NewReplacer("{P}", "2", "{EMPTY}", "3", "{BUSY}", "4", "{X}", fmt.Sprint(outsiderItem), "{N}", fmt.Sprint(itemNumber),
		"{TRASH}", fmt.Sprint(outsiderTrash), "{ARCHIVED}", fmt.Sprint(outsiderArchived), "{ACTIVE}", fmt.Sprint(outsiderActiveSprint))
}

// noTargets fills in ids that nothing has.
var noTargets = strings.NewReplacer("{P}", "9999", "{EMPTY}", "9999", "{BUSY}", "9999", "{X}", "9999", "{N}", "9999",
	"{TRASH}", "9999", "{ARCHIVED}", "9998", "{ACTIVE}", "9999")

func (c outsiderCase) send(t *testing.T, h http.Handler, pattern, session string, fill *strings.Replacer) *httptest.ResponseRecorder {
	t.Helper()
	method, _, _ := strings.Cut(pattern, " ")
	if c.upload {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, multipartImageRequest(t, method, fill.Replace(c.path), "a.png", "image/png", pngBytes(), session))
		return w
	}
	return requestWithCookie(h, method, fill.Replace(c.path), fill.Replace(c.body), session)
}

// ifNoneMatchAny makes every request match whatever ETag the answer has.
func ifNoneMatchAny(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("If-None-Match", "*")
		h.ServeHTTP(w, r)
	})
}

// loginSpy records which projects the login handler may use.
type loginSpy struct {
	*memoryRepo
	access projectAccess
}

func (s *loginSpy) GetUserByLoginName(ctx context.Context, name string) (User, error) {
	s.access = projectAccessFrom(ctx)
	return s.memoryRepo.GetUserByLoginName(ctx, name)
}

// A route that is reached without signing in may use no project.
func TestRequestsWithoutAUserUseNoProject(t *testing.T) {
	t.Parallel()
	spy := &loginSpy{memoryRepo: fresh(), access: allProjects()}
	requestWithCookie(NewHandler(spy), "POST", "/api/auth/login", `{"loginName":"nobody","password":"x"}`, "")
	if spy.access.allows(1) {
		t.Error("the login request may use project 1")
	}
}

// Someone outside a project gets the same answer for it as for a project that does not exist, and
// changes nothing.
func TestOutsiderCannotUseAnyProjectRoute(t *testing.T) {
	t.Parallel()
	for _, pattern := range routeAccessTable[routeProject] {
		c, ok := outsiderCases[pattern]
		if !ok {
			if outsiderUntargeted[pattern] == "" {
				t.Errorf("%s has no request in outsiderCases", pattern)
			}
			continue
		}
		t.Run(pattern, func(t *testing.T) {
			t.Parallel()
			_, h, admin := outsiderFixture(t, 1)
			if res := c.send(t, h, pattern, admin, outsiderTargets(outsiderItem)); res.Code >= 300 {
				t.Fatalf("as an admin = %d %s: the request proves nothing", res.Code, res.Body)
			}

			m, h, outsider := outsiderFixture(t, 2)
			before := outsiderState(m)
			got := c.send(t, h, pattern, outsider, outsiderTargets(outsiderItem))
			for name, after := range outsiderState(m) {
				if after != before[name] {
					t.Errorf("changed %s:\n%s\nwant\n%s", name, after, before[name])
				}
			}
			missing := c.send(t, h, pattern, outsider, noTargets)
			if got.Code != missing.Code || got.Body.String() != missing.Body.String() {
				t.Errorf("= %d %s, want the answer for an unknown id: %d %s", got.Code, got.Body, missing.Code, missing.Body)
			}
			if again := c.send(t, ifNoneMatchAny(h), pattern, outsider, outsiderTargets(outsiderItem)); again.Code == http.StatusNotModified {
				t.Error("= 304 for someone who kept the ETag")
			}
		})
	}
}

// The sprint is the caller's own; only the item is not.
func TestSprintTakesNoItemOfAnotherProject(t *testing.T) {
	m, h, outsider := outsiderFixture(t, 2)
	sprint, err := m.CreateSprint(t.Context(), SprintCreateInput{ProjectID: 1, Name: "mine", StartDate: "2027-02-01", EndDate: "2027-02-07"})
	if err != nil {
		t.Fatal(err)
	}
	put := func(item int64) *httptest.ResponseRecorder {
		return requestWithCookie(h, "PUT", fmt.Sprintf("/api/sprints/%d/items?projectId=1", sprint.ID), fmt.Sprintf(`{"itemIds":[%d]}`, item), outsider)
	}
	got, missing := put(outsiderItem), put(9999)
	if got.Code != 404 || got.Body.String() != missing.Body.String() {
		t.Errorf("= %d %s, want the answer for an unknown id: %d %s", got.Code, got.Body, missing.Code, missing.Body)
	}
}

func TestRefinedItemWithoutAProjectDoesNotCallTheAI(t *testing.T) {
	m := fresh()
	session := memberSession(t, m)
	m.members = map[int64][]int64{}
	f := &fakeFormatter{fn: ok("題名", "説明")}
	w := requestWithCookie(newRefined(m, f), "POST", "/api/items/refined", `{"title":"x"}`, session)
	if w.Code != 400 || f.callCount() != 0 {
		t.Errorf("= %d %s after %d AI calls, want 400 without one", w.Code, w.Body, f.callCount())
	}
}

// thisSunday is the start of the current week as the weekly report counts it.
func thisSunday() string {
	now := time.Now().UTC()
	return now.AddDate(0, 0, -int(now.Weekday())).Format("2006-01-02")
}

type outsiderList struct{ method, path, body string }

// outsiderLists are requests that name no project, or only one the outsider uses, and must not show the others.
func outsiderLists() []outsiderList {
	return []outsiderList{
		{"GET", "/api/projects", ""},
		{"GET", "/api/board", ""},
		{"GET", "/api/board/meta", ""},
		{"GET", "/api/backlog", ""},
		{"GET", "/api/users", ""},
		{"GET", "/api/weekly-reports/suggestions?weekStart=" + thisSunday(), ""},
		{"PATCH", "/api/board/settings", `{"cardLayout":"free"}`},
		{"PATCH", "/api/board/settings", `{"cardLayout":"pack"}`}, // answers with the items it moved
		{"POST", "/api/items/refined", `{"title":"下書きタイトルです"}`},
		{"POST", "/api/pr-titles", `{"urls":["` + outsiderPRURL + `"]}`},
	}
}

func (l outsiderList) check(t *testing.T, h http.Handler, session string) {
	t.Helper()
	if res := requestWithCookie(h, l.method, l.path, l.body, session); res.Code >= 300 || strings.Contains(res.Body.String(), outsiderSecret) {
		t.Errorf("= %d %s, want success without %q", res.Code, res.Body, outsiderSecret)
	}
}

func TestOutsiderListsLeakNothing(t *testing.T) {
	t.Parallel()
	_, h, outsider := outsiderFixture(t, 2)
	for _, tc := range outsiderLists() {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) { tc.check(t, h, outsider) })
	}
}

// seedOutsiderRecords adds the records that hang on project 2 and not on an item. The conversation
// belongs to owner, who may have been a member once.
func seedOutsiderRecords(t *testing.T, m *memoryRepo, ctx context.Context, owner int64, blobs BlobStorage) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const id = outsiderItem
	m.nextAttachmentID, m.nextProjectAIConversationID, m.nextProjectAIProposalID, m.nextProjectAIChatImageID = id, id-1, id-1, id-1
	_, err := m.CreateAttachment(ctx, blobs, id, "description", nil, outsiderSecret, "image/png", 0, strings.NewReader(string(pngBytes())), nil)
	must(err)
	_, err = m.CreateProjectAIChatImage(ctx, 2, owner, "image/png", pngBytes())
	must(err)
	_, err = m.AppendProjectAITurn(ctx, 2, owner, nil, ProjectAITurn{
		Title: outsiderSecret, UserBody: outsiderSecret, AssistantBody: outsiderSecret,
		Proposals: []ProjectAIProposalDraft{{Kind: ProposalKindItemCreate, Title: new(outsiderSecret)}},
	})
	must(err)
	_, err = m.CreateItemTemplate(ctx, 2, ItemTemplateInput{Name: outsiderSecret})
	must(err)
	_, err = m.CreateRoadmapNode(ctx, 2, RoadmapNodeInput{Title: outsiderSecret})
	must(err)
	m.nextInvitationID = id - 1
	_, _, err = m.InviteToProject(ctx, 2, 1, outsiderSecret+"-guest", time.Now())
	must(err)

	now, end := time.Now().UTC(), "2027-01-10"
	m.ensureCoverage()
	m.ensurePerf()
	m.ensureRecurring()
	m.ensureSprints()
	m.coverageRecords[id] = CoverageRecord{ID: id, ProjectID: 2, Note: outsiderSecret, CreatedByUserID: 1, CreatedAt: now}
	m.perfRecords[id] = PerfRecord{ID: id, ProjectID: 2, Label: outsiderSecret, CreatedByUserID: 1, CreatedAt: now}
	m.codeLineRecords = map[int64]CodeLineRecord{id: {ID: id, ProjectID: 2, Note: outsiderSecret, CreatedByUserID: 1, CreatedAt: now}}
	m.recurringRules[id] = RecurringRule{ID: id, ProjectID: 2, Name: outsiderSecret, Title: "t", Cron: "0 9 * * 1", Timezone: "UTC", ColumnID: 1, IntervalWeeks: 1, CreatedAt: now}
	m.sprints[id] = Sprint{ID: id, ProjectID: 2, Name: outsiderSecret, StartDate: "2027-01-04", EndDate: &end, Status: SprintStatusPlanned, CreatedAt: now, UpdatedAt: now}
	active := m.sprints[id]
	active.ID, active.ProjectID, active.Status = outsiderActiveSprint, 4, SprintStatusActive
	m.sprints[active.ID] = active
	m.sprintWeeklyRules = map[int64]SprintWeeklyRule{id: {ID: id, ProjectID: 2, Name: outsiderSecret, Enabled: true}}
}

func outsiderOptions(blobs BlobStorage) []Option {
	chat := &fakeProjectChatter{fn: func(context.Context, string, []ChatTurn, ToolRunner) (string, int64, int64, error) {
		return "a", 1, 1, nil
	}}
	titles := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"title":"` + outsiderSecret + `"}`))}, nil
	})
	return []Option{
		WithBlobStorage(blobs), WithAIChat(chat),
		WithItemFormatter(&fakeFormatter{fn: ok("t", "d")}),
		WithPRTitleResolver(NewPRTitleResolver(titles)),
	}
}
