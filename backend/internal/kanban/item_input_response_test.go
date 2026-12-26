package kanban

// アイテムの作成・更新・by-number の変更の HTTP 応答（ステータス・文言・判定の順）を固定する特性テスト。

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	wantBadJSON     = "入力を確認してください。有効なJSONが必要です。"
	wantACLKeys     = "アクセス設定は専用 API で更新してください。"
	wantRelated     = "関連の内容を確認してください（アイテム番号・URL・重複・自分自身は不可）。"
	wantAssignee    = "対応者は60文字以内で、制御文字を含めず入力してください。"
	wantCloseReason = "Close理由は2000文字以内で入力してください。"
	wantFavorite    = "お気に入りは true または false で指定してください。"
	wantDueAt       = "期限はタイムゾーン付きの日時（例: 2026-11-17T08:30:00Z）で指定してください。"
	wantNoChange    = "変更するプロパティが必要です。"
	wantPRURL       = "GitHub PRのURLを入力してください。例: https://github.com/owner/repo/pull/1"
	wantTitle       = "タイトルは1〜200文字で入力してください。"
	wantDescription = "説明は10000文字以内で入力してください。"
	wantSolution    = "ソリューションは10000文字以内で入力してください。"
	wantColumn      = "ステータスを選んでください。"
	wantProject     = "プロジェクトを確認してください。"
	wantCreateBase  = "タイトルは1〜200文字、説明は10000文字以内で入力し、ステータスを選んでください。"
)

func requireMessage(t *testing.T, name string, code int, body string, wantCode int, want string) {
	t.Helper()
	var got struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("%s: %v: %s", name, err, body)
	}
	if code != wantCode || got.Message != want {
		t.Errorf("%s: %d %q, want %d %q", name, code, got.Message, wantCode, want)
	}
}

func inputFixture() *memoryRepo {
	m := fresh()
	m.cards[5] = Item{ID: 5, Number: 9, ProjectID: 1, ColumnID: 1, Title: "t", Description: "d", PRURLs: []string{}}
	return m
}

func TestUpdateItemRejectionsKeepTheirMessageAndOrder(t *testing.T) {
	long := strings.Repeat("a", 10001)
	_, _, wantLabels := parseItemLabelIDs(json.RawMessage(`"x"`))
	h := NewHandler(inputFixture())
	for _, tt := range []struct{ name, body, want string }{
		{"broken JSON", `{`, wantBadJSON},
		{"ACL key before field checks", `{"viewAccess":"open","title":""}`, wantACLKeys},
		{"empty object", `{}`, wantNoChange},
		{"null title only", `{"title":null}`, wantNoChange},
		{"null closeReason only", `{"closeReason":null}`, wantNoChange},
		{"null relatedItems", `{"relatedItems":null}`, wantRelated},
		{"relatedItems of a wrong type", `{"relatedItems":"x"}`, wantRelated},
		{"null assignee", `{"assignee":null}`, wantAssignee},
		{"assignee of a wrong type", `{"assignee":1}`, wantAssignee},
		{"assignee with a control character", `{"assignee":"x\ny"}`, wantAssignee},
		{"closeReason of a wrong type", `{"closeReason":1}`, wantCloseReason},
		{"closeReason too long", `{"closeReason":"` + long + `"}`, wantCloseReason},
		{"null favorite", `{"favorite":null}`, wantFavorite},
		{"favorite of a wrong type", `{"favorite":"yes"}`, wantFavorite},
		{"dueAt of a wrong type", `{"dueAt":1}`, wantDueAt},
		{"empty dueAt", `{"dueAt":""}`, wantDueAt},
		{"dueAt without a zone", `{"dueAt":"2026-01-01T00:00:00"}`, wantDueAt},
		{"bad labelIds", `{"labelIds":"x"}`, wantLabels},
		{"bad prUrls", `{"prUrls":["x"]}`, wantPRURL},
		{"blank title", `{"title":"  "}`, wantTitle},
		{"long description", `{"description":"` + long + `"}`, wantDescription},
		{"long solution", `{"solution":"` + long + `"}`, wantSolution},
		{"column 0", `{"columnId":0}`, wantColumn},
		{"project 0", `{"projectId":0}`, wantProject},
		{"related before assignee", `{"assignee":null,"relatedItems":null}`, wantRelated},
		{"assignee before closeReason", `{"closeReason":1,"assignee":null}`, wantAssignee},
		{"closeReason before favorite", `{"favorite":null,"closeReason":1}`, wantCloseReason},
		{"favorite before dueAt", `{"dueAt":"","favorite":null}`, wantFavorite},
		{"dueAt before labelIds", `{"labelIds":"x","dueAt":""}`, wantDueAt},
		{"labelIds before title", `{"title":"","labelIds":"x"}`, wantLabels},
		{"labelIds before prUrls", `{"prUrls":["x"],"labelIds":"x"}`, wantLabels},
		{"raw field before pointer field", `{"title":"","assignee":null}`, wantAssignee},
		{"prUrls before title", `{"title":"","prUrls":["x"]}`, wantPRURL},
		{"title before description", `{"description":"` + long + `","title":""}`, wantTitle},
		{"description before solution", `{"solution":"` + long + `","description":"` + long + `"}`, wantDescription},
		{"solution before column", `{"columnId":0,"solution":"` + long + `"}`, wantSolution},
		{"column before project", `{"projectId":0,"columnId":0}`, wantColumn},
	} {
		w := request(h, "PATCH", "/api/items/5", tt.body)
		requireMessage(t, tt.name, w.Code, w.Body.String(), 400, tt.want)
	}
	if w := request(h, "PATCH", "/api/items/x", `{`); w.Code != 400 || !strings.Contains(w.Body.String(), "アイテムIDが不正です。") {
		t.Errorf("path id before the body: %d %s", w.Code, w.Body)
	}
	if w := request(h, "PATCH", "/api/items/999", `{"acl":{}}`); w.Code != 400 {
		t.Errorf("ACL key before lookup: %d", w.Code)
	}
	if w := request(h, "PATCH", "/api/items/999", `{"title":""}`); w.Code != 404 {
		t.Errorf("lookup before field checks: %d", w.Code)
	}
}

func TestUpdateItemAppliesParsedValues(t *testing.T) {
	m := inputFixture()
	w := request(NewHandler(m), "PATCH", "/api/items/5", `{"title":"  新  ","assignee":"claude","closeReason":" r ","favorite":true,"dueAt":"2026-11-17T08:30:45Z"}`)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	got := m.cards[5]
	if got.Title != "新" || got.Assignee != "Claude" || got.CloseReason != "r" || !got.Favorite || got.DueAt == nil || got.DueAt.Second() != 0 {
		t.Fatalf("%+v", got)
	}
	if w = request(NewHandler(m), "PATCH", "/api/items/5", `{"dueAt":null}`); w.Code != 200 || m.cards[5].DueAt != nil {
		t.Fatalf("clear due: %d %v", w.Code, m.cards[5].DueAt)
	}
}

func TestUpdateItemChecksRelatedPeerBeforeLaterFields(t *testing.T) {
	m, open, secret, _, sess := relatedACLFixture(t)
	body := `{"relatedItems":[{"kind":"item","number":` + strconv.FormatInt(secret.Number, 10) + `,"projectId":1}],"assignee":null,"title":""}`
	w := requestWithCookie(NewHandler(m), "PATCH", "/api/items/"+strconv.FormatInt(open.ID, 10), body, sess.ID)
	requireMessage(t, "forbidden peer", w.Code, w.Body.String(), 403, msgEditForbidden)
}

func TestCreateItemRejectionsKeepTheirMessage(t *testing.T) {
	long := strings.Repeat("a", 10001)
	h := NewHandler(inputFixture())
	for _, tt := range []struct{ name, body, want string }{
		{"prUrls", `{"title":"a","columnId":1,"prUrls":["x"]}`, wantPRURL},
		{"related", `{"title":"a","columnId":1,"relatedItems":[{"kind":"?"}]}`, wantRelated},
		{"title", `{"title":" ","columnId":1}`, wantCreateBase},
		{"project", `{"title":"a","columnId":1,"projectId":0}`, wantProject},
		{"assignee", `{"title":"a","columnId":1,"assignee":"x\ny"}`, wantAssignee},
		{"closeReason", `{"title":"a","columnId":1,"closeReason":"` + long + `"}`, wantCloseReason},
		{"solution", `{"title":"a","columnId":1,"solution":"` + long + `"}`, wantSolution},
	} {
		w := request(h, "POST", "/api/items", tt.body)
		requireMessage(t, tt.name, w.Code, w.Body.String(), 400, tt.want)
	}
}

func TestByNumberChangesRejectTheBodyBeforeTheLookup(t *testing.T) {
	h := NewHandler(inputFixture())
	for _, tt := range []struct {
		name, path, body, want string
		code                   int
	}{
		{"assignee missing", "/api/items/by-number/999/assignee", `{}`, "assignee を指定してください。", 400},
		{"assignee invalid", "/api/items/by-number/999/assignee", `{"assignee":"x\ny"}`, wantAssignee, 400},
		{"status blank", "/api/items/by-number/999/status", `{"status":" "}`, "ステータス名は1〜60文字で入力してください。", 400},
	} {
		w := request(h, "PATCH", tt.path, tt.body)
		requireMessage(t, tt.name, w.Code, w.Body.String(), tt.code, tt.want)
	}
	if w := request(h, "PATCH", "/api/items/by-number/999/status", `{"status":"無い"}`); w.Code != 404 {
		t.Errorf("unknown number before the column lookup: %d %s", w.Code, w.Body)
	}
	if w := request(h, "PATCH", "/api/items/by-number/9/status", `{"status":"Doing","assignee":"Claude"}`); w.Code != 200 {
		t.Errorf("status change: %d %s", w.Code, w.Body)
	}
	if w := request(h, "PATCH", "/api/items/by-number/9/assignee", `{"assignee":"claude"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"assignee":"Claude"`) {
		t.Errorf("assignee change: %d %s", w.Code, w.Body)
	}
}

func TestByNumberChangesRefuseArchivedItems(t *testing.T) {
	m := inputFixture()
	archived := m.cards[5]
	at := time.Now().UTC()
	archived.ArchivedAt = &at
	m.cards[5] = archived
	h := NewHandler(m)
	for _, tt := range []struct{ path, body string }{
		{"/api/items/by-number/9/status", `{"status":"Doing"}`},
		// The permission and archive checks come before the column lookup and the field checks.
		{"/api/items/by-number/9/status", `{"status":"無い"}`},
		{"/api/items/by-number/9/assignee", `{"assignee":"claude"}`},
		{"/api/items/5", `{"title":""}`},
		{"/api/items/5", `{"assignee":null}`},
		{"/api/items/5", `{}`},
	} {
		w := request(h, "PATCH", tt.path, tt.body)
		requireMessage(t, tt.path+" "+tt.body, w.Code, w.Body.String(), 409, "アーカイブを解除してから変更してください。")
	}
}

func TestItemChangesCheckPermissionBeforeTheFields(t *testing.T) {
	m, _, secret, _, sess := relatedACLFixture(t)
	h := NewHandler(m)
	byID := "/api/items/" + strconv.FormatInt(secret.ID, 10)
	byNumber := "/api/items/by-number/" + strconv.FormatInt(secret.Number, 10)
	for _, tt := range []struct{ path, body string }{
		{byID, `{"title":""}`},
		{byID, `{"assignee":null}`},
		{byID, `{}`},
		{byNumber + "/status", `{"status":"無い"}`},
		{byNumber + "/assignee", `{"assignee":"claude"}`},
	} {
		w := requestWithCookie(h, "PATCH", tt.path, tt.body, sess.ID)
		requireMessage(t, tt.path+" "+tt.body, w.Code, w.Body.String(), 403, msgViewForbidden)
	}
}

func TestRelatedItemErrorFromTheStoreKeepsItsMessage(t *testing.T) {
	w := httptest.NewRecorder()
	fail(w, ErrRelatedItem)
	requireMessage(t, "ErrRelatedItem", w.Code, w.Body.String(), 400, wantRelated)
}

func TestUpdateItemRefusesEveryAccessKey(t *testing.T) {
	h := NewHandler(inputFixture())
	for _, key := range []string{"viewAccess", "editAccess", "viewUserIds", "editUserIds", "acl", "createdByUserId"} {
		w := request(h, "PATCH", "/api/items/5", `{"`+key+`":null,"title":"a"}`)
		requireMessage(t, key, w.Code, w.Body.String(), 400, wantACLKeys)
	}
}
