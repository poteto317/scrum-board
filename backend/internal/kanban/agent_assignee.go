package kanban

import (
	"errors"
	"net/http"
	"slices"
	"strings"
)

// ErrAgentAssignee refuses a move out of Todo that does not say which agent takes the item.
var ErrAgentAssignee = errors.New("agent assignee required")

const codeAgentAssigneeRequired = "assignee_required"

var msgAgentAssigneeRequired = "Todo から動かすときは、対応するエージェントを assignee に指定してください。" +
	strings.Join(PresetAssignees, " / ") + " のうち、自分に当たるものを、状態の変更と同じリクエストで送ります。"

// fromBrowser tells the UI from agents (curl, scripts, MCP), which use the login or the key of a person.
// It relies on the same headers as withOriginGuard: browsers send Origin on every state change.
func fromBrowser(r *http.Request) bool {
	return r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != ""
}

// requireAgentAssignee returns ErrAgentAssignee when an agent moves item out of Todo and p does not name
// one of PresetAssignees. A name the item already has does not count: an earlier agent may have left it.
func (h handler) requireAgentAssignee(r *http.Request, item Item, p ItemPatch) error {
	if fromBrowser(r) || p.ColumnID == nil || *p.ColumnID == item.ColumnID {
		return nil
	}
	if p.Assignee != nil && slices.Contains(PresetAssignees, *p.Assignee) {
		return nil
	}
	leaves, err := h.isTodoColumn(r, item.ProjectID, item.ColumnID)
	if err != nil || !leaves {
		return err
	}
	// A project the caller may not use gets the answer of one that does not exist: no look at its columns.
	if p.ProjectID != nil && *p.ProjectID != item.ProjectID && projectAccessFrom(r.Context()).allows(*p.ProjectID) {
		staysTodo, err := h.isTodoColumn(r, *p.ProjectID, *p.ColumnID)
		if err != nil || staysTodo {
			return err
		}
	}
	return ErrAgentAssignee
}

// isTodoColumn is false for every column of a project without a Todo column.
func (h handler) isTodoColumn(r *http.Request, projectID, columnID int64) (bool, error) {
	todo, err := h.repo.GetColumnByName(r.Context(), projectID, todoColumnName)
	if errors.Is(err, ErrColumn) {
		return false, nil
	}
	return err == nil && todo.ID == columnID, err
}
