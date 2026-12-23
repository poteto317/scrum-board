package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The tests in this file pin the replies of the fail* functions and of the ?projectId= check.

const (
	preambleProjectIDMissing = "projectId を指定してください。"
	preambleProjectIDInvalid = "projectId は正の整数で指定してください。"
	preambleProjectNotFound  = "プロジェクトが見つかりません。"
	preambleRequestFailed    = "処理に失敗しました。時間をおいて再試行してください。"
)

func TestNotFoundFunctions(t *testing.T) {
	cases := []struct {
		name    string
		fail    func(http.ResponseWriter, error)
		message string
		// failSprintWeekly compares with ==, so a wrapped ErrNotFound is left to fail.
		wrapped bool
	}{
		{"failCoverage", failCoverage, "カバレッジ記録が見つかりません。", true},
		{"failPerf", failPerf, "計測記録が見つかりません。", true},
		{"failItemTemplate", failItemTemplate, "テンプレートが見つかりません。", true},
		{"failCommandTemplate", failCommandTemplate, "テンプレートが見つかりません。", true},
		{"failProject", failProject, preambleProjectNotFound, true},
		{"failLabel", failLabel, "ラベルが見つかりません。", true},
		{"failProjectAIConversation", failProjectAIConversation, "会話が見つかりません。", true},
		{"failSprintWeekly", failSprintWeekly, "週次ルールが見つかりません。", false},
		{"failSprint", failSprint, "スプリントが見つかりません。", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := func(err error, status int, message string) {
				t.Helper()
				w := httptest.NewRecorder()
				c.fail(w, err)
				assertPreambleReply(t, w, status, message)
			}
			check(ErrNotFound, 404, c.message)
			if c.wrapped {
				check(fmt.Errorf("x: %w", ErrNotFound), 404, c.message)
			}
			check(ErrDuplicate, 409, "同じ名前の列がすでにあります。")
			check(errors.New("boom"), 500, preambleRequestFailed)
		})
	}
}

func TestFailSprintBranches(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"ErrSprint", ErrSprint, 400, "スプリントの入力内容を確認してください。"},
		{"errSprintInput", errSprintInput{msg: "x"}, 400, "スプリントの入力内容を確認してください。"},
		{"ErrSprintConflict", ErrSprintConflict, 409, "スプリントの状態またはメンバーの重複を確認してください。"},
		{"ErrProject", ErrProject, 400, "プロジェクト名は1〜80文字、または存在するプロジェクトを指定してください。"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			failSprint(w, c.err)
			assertPreambleReply(t, w, c.status, c.message)
		})
	}
}

type failingCodeLineDelete struct {
	CodeLineRepository
	err error
}

func (f failingCodeLineDelete) DeleteCodeLineRecord(context.Context, int64, int64) error {
	return f.err
}

func TestDeleteCodeLineRecordErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"not found", ErrNotFound, 404, "コード行数の記録が見つかりません。"},
		{"other", errors.New("boom"), 500, preambleRequestFailed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := codeLineHandler{
				repo:             failingCodeLineDelete{err: c.err},
				requireProjectID: func(http.ResponseWriter, *http.Request) (int64, bool) { return 1, true },
			}
			r := preambleRequest(&preambleAdmin, "")
			r.SetPathValue("id", "5")
			w := httptest.NewRecorder()
			h.deleteCodeLineRecord(w, r)
			assertPreambleReply(t, w, c.status, c.message)
		})
	}
}

func TestRequireProjectIDFromQuery(t *testing.T) {
	checks := []struct {
		name  string
		check func(handler, http.ResponseWriter, *http.Request) (int64, bool)
	}{
		{"requireQueryProjectID", handler.requireQueryProjectID},
		{"requireRoadmapProject", func(h handler, w http.ResponseWriter, r *http.Request) (int64, bool) {
			p, ok := h.requireRoadmapProject(w, r)
			return p.ID, ok
		}},
	}
	rejected := []struct {
		query   string
		message string
	}{
		{"", preambleProjectIDMissing},
		{"?projectId=", preambleProjectIDInvalid},
		{"?projectId=0", preambleProjectIDInvalid},
		{"?projectId=-1", preambleProjectIDInvalid},
		{"?projectId=x", preambleProjectIDInvalid},
		{"?projectId=9223372036854775808", preambleProjectIDInvalid},
		{"?projectId=1&projectId=1", preambleProjectIDInvalid},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			call := func(h handler, query string) (*httptest.ResponseRecorder, int64, bool) {
				w := httptest.NewRecorder()
				id, ok := c.check(h, w, httptest.NewRequest(http.MethodGet, "/"+query, nil))
				return w, id, ok
			}
			for _, q := range rejected {
				// No repository: the query is rejected before anything is read.
				t.Logf("query %q", q.query)
				w, _, ok := call(handler{}, q.query)
				if ok {
					t.Fatal("allowed to go on")
				}
				assertPreambleReply(t, w, 400, q.message)
			}
			w, _, ok := call(handler{repo: fresh()}, "?projectId=999")
			if ok {
				t.Fatal("unknown project: allowed to go on")
			}
			assertPreambleReply(t, w, 404, preambleProjectNotFound)
			if w, id, ok := call(handler{repo: fresh()}, "?projectId=1"); !ok || id != 1 || w.Body.Len() != 0 {
				t.Fatalf("1: (%d, %v) %s", id, ok, w.Body)
			}
		})
	}
}

// anyProjectTemplates lists templates for every project, so that listItemTemplates answers 404 for
// an unknown project only when its own project check does.
type anyProjectTemplates struct{ *memoryRepo }

func (anyProjectTemplates) ListItemTemplatesEnsuringSeeds(context.Context, int64) ([]ItemTemplate, error) {
	return nil, nil
}

// The handlers that call the ?projectId= check with the existence check.
func TestProjectIDCallers(t *testing.T) {
	member := User{ID: 2, LoginName: "member", DisplayName: "member", Role: RoleMember}
	cases := []struct {
		name string
		call func(handler, http.ResponseWriter, *http.Request)
		// id is the path value: "5" where the record id is read before the project.
		id         string
		adminWrite bool
	}{
		{"listItemTemplates", handler.listItemTemplates, "x", false},
		{"createItemTemplate", handler.createItemTemplate, "x", true},
		{"updateItemTemplate", handler.updateItemTemplate, "x", true},
		{"reorderItemTemplates", handler.reorderItemTemplates, "x", true},
		{"deleteItemTemplate", handler.deleteItemTemplate, "x", true},
		{"listPerfRecords", handler.listPerfRecords, "x", false},
		{"getPerfRecord", handler.getPerfRecord, "5", false},
		{"createPerfRecord", handler.createPerfRecord, "x", false},
		{"deletePerfRecord", handler.deletePerfRecord, "5", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			check := func(user *User, query string, status int, message string) {
				t.Helper()
				r := preambleRequest(user, "{")
				r.SetPathValue("id", c.id)
				r.URL.RawQuery = query
				w := httptest.NewRecorder()
				c.call(handler{repo: anyProjectTemplates{fresh()}}, w, r)
				assertPreambleReply(t, w, status, message)
			}
			check(&preambleAdmin, "", 400, preambleProjectIDMissing)
			check(&preambleAdmin, "projectId=999", 404, preambleProjectNotFound)
			if c.adminWrite {
				check(nil, "", 401, preambleLoginRequired)
				check(&member, "", 403, preambleForbidden)
			}
		})
	}
	// The record id is read before the project.
	for _, c := range []struct {
		name string
		call func(handler, http.ResponseWriter, *http.Request)
	}{
		{"getPerfRecord", handler.getPerfRecord},
		{"deletePerfRecord", handler.deletePerfRecord},
	} {
		t.Run(c.name+"/id first", func(t *testing.T) {
			w := httptest.NewRecorder()
			c.call(handler{}, w, preambleRequest(&preambleAdmin, ""))
			assertPreambleReply(t, w, 400, "計測記録IDが不正です。")
		})
	}
}
