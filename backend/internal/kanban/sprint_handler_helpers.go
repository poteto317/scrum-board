package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
)

func suggestedVelocity(columns projectColumns, items []SprintItem) int {
	var doneID int64
	found := false
	for _, col := range columns {
		// Velocity counts Done only, not Close (sprint design).
		if col.role() == ColumnRoleDone {
			doneID = col.ID
			found = true
			break
		}
	}
	if !found {
		return 0
	}
	n := 0
	for _, it := range items {
		if it.ColumnID == doneID {
			n++
		}
	}
	return n
}

// summarizeSprintsForResponse applies ACL filtering to a list: each sprint keeps only its count of
// visible members (items cleared, suggestedVelocity zero). The members of all the sprints are
// checked together, so the work does not grow with the number of sprints.
func (h handler) summarizeSprintsForResponse(ctx context.Context, list []Sprint, user *User) ([]Sprint, error) {
	var all []SprintItem
	for _, s := range list {
		all = append(all, s.Items...)
	}
	vis, err := h.visibleSprintItemIDs(ctx, all, user)
	if err != nil {
		return nil, err
	}
	out := make([]Sprint, 0, len(list))
	for _, s := range list {
		n := 0
		for _, it := range s.Items {
			if _, ok := vis[it.ID]; ok {
				n++
			}
		}
		s.ItemCount = n
		s.Items = nil
		s.SuggestedVelocity = 0
		out = append(out, s)
	}
	return out, nil
}

// enrichSprintForResponse applies ACL filtering to one sprint and fills suggestedVelocity (detail).
func (h handler) enrichSprintForResponse(ctx context.Context, s Sprint, user *User) (Sprint, error) {
	filtered, err := h.filterSprintItems(ctx, s.Items, user)
	if err != nil {
		return Sprint{}, err
	}
	s.ItemCount = len(filtered)
	s.Items = filtered
	if s.Items == nil {
		s.Items = []SprintItem{}
	}
	columns, err := h.repo.Columns(ctx)
	if err != nil {
		return Sprint{}, err
	}
	s.SuggestedVelocity = suggestedVelocity(columnsOf(columns, s.ProjectID), filtered)
	return s, nil
}

func sprintDetailResponseBody(s Sprint) any {
	return struct {
		ID                int64        `json:"id"`
		ProjectID         int64        `json:"projectId"`
		Name              string       `json:"name"`
		Goal              string       `json:"goal"`
		StartDate         string       `json:"startDate"`
		EndDate           *string      `json:"endDate"`
		Status            SprintStatus `json:"status"`
		Velocity          *int         `json:"velocity"`
		SuggestedVelocity int          `json:"suggestedVelocity"`
		ItemCount         int          `json:"itemCount"`
		Items             []SprintItem `json:"items"`
		CreatedAt         interface{}  `json:"createdAt"`
		UpdatedAt         interface{}  `json:"updatedAt"`
	}{
		ID: s.ID, ProjectID: s.ProjectID, Name: s.Name, Goal: s.Goal,
		StartDate: s.StartDate, EndDate: s.EndDate, Status: s.Status, Velocity: s.Velocity,
		SuggestedVelocity: s.SuggestedVelocity, ItemCount: s.ItemCount, Items: s.Items,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func parseSprintVelocityJSON(raw json.RawMessage) (int, error) {
	var num json.Number
	if err := json.Unmarshal(raw, &num); err != nil {
		return 0, ErrSprint
	}
	f, err := num.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < 0 || f > float64(math.MaxInt32) {
		return 0, ErrSprint
	}
	return int(f), nil
}

type errSprintInput struct {
	msg string
}

func (e errSprintInput) Error() string { return e.msg }
func (e errSprintInput) Unwrap() error { return ErrSprint }

func validateReplaceSprintItemIDs(ids []int64) error {
	seen := map[int64]struct{}{}
	for _, id := range ids {
		if id <= 0 {
			return errSprintInput{msg: "itemIds の各要素は正の整数である必要があります。"}
		}
		if _, dup := seen[id]; dup {
			return errSprintInput{msg: "itemIds に重複があります。"}
		}
		seen[id] = struct{}{}
	}
	return nil
}

func (h handler) prepareReplaceSprintItems(
	w http.ResponseWriter,
	r *http.Request,
	existing Sprint,
	itemIDs []int64,
) (retainIDs []int64, ok bool) {
	ctx := r.Context()
	userPtr := requestUserPtr(r)
	for _, id := range itemIDs {
		item, err := h.repo.GetItem(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				reply(w, 404, map[string]string{"message": "アイテムが見つかりません。"})
				return nil, false
			}
			fail(w, err)
			return nil, false
		}
		if !projectAccessFrom(ctx).allows(item.ProjectID) {
			fail(w, ErrNotFound)
			return nil, false
		}
		if item.ProjectID != existing.ProjectID {
			invalid(w, "スプリントと同じプロジェクトのアイテムのみ追加できます。")
			return nil, false
		}
		// Not requireActiveEdit: members that were archived are submitted again and kept, and adding
		// an archived item is refused by the store (checkSprintMemberEligible).
		if _, ok := h.requireEdit(w, r, item); !ok {
			return nil, false
		}
	}
	visible, err := h.filterSprintItems(ctx, existing.Items, userPtr)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	submitted := map[int64]struct{}{}
	for _, id := range itemIDs {
		submitted[id] = struct{}{}
	}
	var removedVisible []int64
	for _, it := range visible {
		if _, ok := submitted[it.ID]; !ok {
			removedVisible = append(removedVisible, it.ID)
		}
	}
	if !h.requireEditOnItemIDs(w, r, removedVisible) {
		return nil, false
	}
	retainIDs, err = h.invisibleSprintMemberIDs(ctx, existing.Items, userPtr)
	if err != nil {
		fail(w, err)
		return nil, false
	}
	return retainIDs, true
}

// loadSprintScoped loads a sprint of a project the caller may use, by id. When ?projectId= is present, the sprint must belong to that project (else 404).
func (h handler) loadSprintScoped(w http.ResponseWriter, r *http.Request, id int64) (Sprint, bool) {
	s, err := h.repo.GetSprint(r.Context(), id)
	if err != nil {
		failSprint(w, err)
		return Sprint{}, false
	}
	if !projectAccessFrom(r.Context()).allows(s.ProjectID) {
		failSprint(w, ErrNotFound)
		return Sprint{}, false
	}
	pid, scoped, err := optionalQueryProjectID(r)
	if err != nil {
		fail(w, err)
		return Sprint{}, false
	}
	if !scoped {
		return s, true
	}
	projects, err := h.repo.ListProjects(r.Context())
	if err != nil {
		fail(w, err)
		return Sprint{}, false
	}
	if !projectIDExists(projects, pid) {
		fail(w, ErrProject)
		return Sprint{}, false
	}
	if s.ProjectID != pid {
		failSprint(w, ErrNotFound)
		return Sprint{}, false
	}
	return s, true
}