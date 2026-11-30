package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

func failRoadmapNode(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrNotFound) {
		reply(w, 404, map[string]string{"message": "ロードマップノードが見つかりません。"})
		return
	}
	if errors.Is(err, ErrRoadmapVerify) {
		reply(w, 409, map[string]string{"message": "紐づくPBIがすべてDoneになるまで動作確認できません。"})
		return
	}
	if errors.Is(err, ErrRoadmapItem) {
		invalid(w, "紐づけるPBIを確認してください。")
		return
	}
	if errors.Is(err, ErrRoadmapParent) {
		invalid(w, "親ノードを確認してください。")
		return
	}
	fail(w, err)
}

func (h handler) requireRoadmapProjectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	pid, ok, err := optionalQueryProjectID(r)
	if err != nil {
		invalid(w, "projectId は正の整数で指定してください。")
		return 0, false
	}
	if !ok {
		invalid(w, "projectId を指定してください。")
		return 0, false
	}
	projects, listErr := h.repo.ListProjects(r.Context())
	if listErr != nil {
		fail(w, listErr)
		return 0, false
	}
	if !projectIDExists(projects, pid) {
		failProject(w, ErrNotFound)
		return 0, false
	}
	return pid, true
}

func roadmapPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || n <= 0 {
		invalid(w, "ロードマップノードIDが不正です。")
		return 0, false
	}
	return n, true
}

func (h handler) listRoadmapNodes(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapView(w, r, pid) {
		return
	}
	records, err := h.repo.ListRoadmapNodes(r.Context(), pid)
	if err != nil {
		fail(w, err)
		return
	}
	user := requestUserPtr(r)
	nodes, err := h.enrichRoadmapNodes(r.Context(), records, user)
	if err != nil {
		fail(w, err)
		return
	}
	if nodes == nil {
		nodes = []RoadmapNode{}
	}
	reply(w, 200, map[string][]RoadmapNode{"nodes": nodes})
}

func (h handler) createRoadmapNode(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	var in RoadmapNodeInput
	if !decode(w, r, &in) {
		return
	}
	title, ok := NormalizeRoadmapNodeTitle(in.Title)
	if !ok {
		invalid(w, "タイトルは1〜200文字で、制御文字を含めず入力してください。")
		return
	}
	desc, ok := NormalizeRoadmapNodeDescription(in.Description)
	if !ok {
		invalid(w, "説明は10000文字以内で入力してください。")
		return
	}
	in.Title, in.Description = title, desc
	rec, err := h.repo.CreateRoadmapNode(r.Context(), pid, in)
	if err != nil {
		failRoadmapNode(w, err)
		return
	}
	user := requestUserPtr(r)
	node, err := h.enrichRoadmapNode(r.Context(), rec, user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 201, node)
}

func (h handler) updateRoadmapNode(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	id, ok := roadmapPathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Title       json.RawMessage `json:"title"`
		Description json.RawMessage `json:"description"`
		Position    json.RawMessage `json:"position"`
		CanvasX     json.RawMessage `json:"canvasX"`
		CanvasY     json.RawMessage `json:"canvasY"`
		ParentID    json.RawMessage `json:"parentId"`
	}
	if !decode(w, r, &body) {
		return
	}
	var patch RoadmapNodePatch
	if len(body.Title) > 0 {
		title, valid := normalizeItemTemplateField(body.Title, NormalizeRoadmapNodeTitle)
		if !valid {
			invalid(w, "タイトルは1〜200文字で、制御文字を含めず入力してください。")
			return
		}
		patch.Title = &title
	}
	if len(body.Description) > 0 {
		desc, valid := normalizeItemTemplateField(body.Description, NormalizeRoadmapNodeDescription)
		if !valid {
			invalid(w, "説明は10000文字以内で入力してください。")
			return
		}
		patch.Description = &desc
	}
	if len(body.Position) > 0 {
		if string(body.Position) == "null" {
			invalid(w, "position を確認してください。")
			return
		}
		var pos int
		if err := json.Unmarshal(body.Position, &pos); err != nil || pos < 0 {
			invalid(w, "position を確認してください。")
			return
		}
		patch.Position = &pos
	}
	if len(body.CanvasX) > 0 {
		var x int
		if err := json.Unmarshal(body.CanvasX, &x); err != nil {
			invalid(w, "canvasX を確認してください。")
			return
		}
		patch.CanvasX = &x
	}
	if len(body.CanvasY) > 0 {
		var y int
		if err := json.Unmarshal(body.CanvasY, &y); err != nil {
			invalid(w, "canvasY を確認してください。")
			return
		}
		patch.CanvasY = &y
	}
	if len(body.ParentID) > 0 {
		if string(body.ParentID) == "null" {
			patch.ClearParent = true
		} else {
			var parentID int64
			if err := json.Unmarshal(body.ParentID, &parentID); err != nil || parentID <= 0 {
				invalid(w, "parentId を確認してください。")
				return
			}
			patch.ParentID = &parentID
		}
	}
	if patch.Title == nil && patch.Description == nil && patch.Position == nil &&
		patch.CanvasX == nil && patch.CanvasY == nil && !patch.ClearParent && patch.ParentID == nil {
		invalid(w, "title・description・position・canvasX・canvasY・parentId のいずれかを指定してください。")
		return
	}
	rec, err := h.repo.UpdateRoadmapNode(r.Context(), pid, id, patch)
	if err != nil {
		failRoadmapNode(w, err)
		return
	}
	user := requestUserPtr(r)
	node, err := h.enrichRoadmapNode(r.Context(), rec, user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, node)
}

func (h handler) deleteRoadmapNode(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	id, ok := roadmapPathID(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteRoadmapNode(r.Context(), pid, id); err != nil {
		failRoadmapNode(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h handler) replaceRoadmapNodeItems(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	id, ok := roadmapPathID(w, r)
	if !ok {
		return
	}
	var in struct {
		ItemNumbers []int64 `json:"itemNumbers"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ItemNumbers == nil {
		invalid(w, "itemNumbers を指定してください。")
		return
	}
	if err := h.repo.ReplaceRoadmapNodeItems(r.Context(), pid, id, in.ItemNumbers); err != nil {
		failRoadmapNode(w, err)
		return
	}
	rec, err := h.repo.GetRoadmapNode(r.Context(), pid, id)
	if err != nil {
		failRoadmapNode(w, err)
		return
	}
	user := requestUserPtr(r)
	node, err := h.enrichRoadmapNode(r.Context(), rec, user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, node)
}

func (h handler) verifyRoadmapNode(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	id, ok := roadmapPathID(w, r)
	if !ok {
		return
	}
	rec, err := h.repo.SetRoadmapNodeVerified(r.Context(), pid, id)
	if err != nil {
		failRoadmapNode(w, err)
		return
	}
	user := requestUserPtr(r)
	node, err := h.enrichRoadmapNode(r.Context(), rec, user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, node)
}

func (h handler) clearRoadmapNodeVerify(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	id, ok := roadmapPathID(w, r)
	if !ok {
		return
	}
	rec, err := h.repo.ClearRoadmapNodeVerified(r.Context(), pid, id)
	if err != nil {
		failRoadmapNode(w, err)
		return
	}
	user := requestUserPtr(r)
	node, err := h.enrichRoadmapNode(r.Context(), rec, user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, 200, node)
}

func (h handler) enrichRoadmapNodes(ctx context.Context, records []RoadmapNodeRecord, user *User) ([]RoadmapNode, error) {
	out := make([]RoadmapNode, 0, len(records))
	for _, rec := range records {
		node, err := h.enrichRoadmapNode(ctx, rec, user)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}

func (h handler) enrichRoadmapNode(ctx context.Context, rec RoadmapNodeRecord, user *User) (RoadmapNode, error) {
	links, err := h.repo.ListRoadmapItemLinks(ctx, rec.ID)
	if err != nil {
		return RoadmapNode{}, err
	}
	itemIDs := make([]int64, 0, len(links))
	for _, l := range links {
		itemIDs = append(itemIDs, l.ItemID)
	}
	aclByID, err := h.repo.ListACLEntriesForItems(ctx, itemIDs)
	if err != nil {
		return RoadmapNode{}, err
	}
	statusInputs := make([]RoadmapStatusInput, 0, len(links))
	visible := make([]RoadmapNodeItemSummary, 0, len(links))
	for _, l := range links {
		canView := false
		if card, err := h.repo.GetItem(ctx, l.ItemID); err == nil {
			st := aclStateFromItem(card)
			if acl, ok := aclByID[l.ItemID]; ok {
				card.ACL = &acl
				st = aclStateFromItem(card)
			}
			canView = CanView(st, user)
		}
		statusInputs = append(statusInputs, RoadmapStatusInput{
			HasLink:       true,
			Trashed:       l.Deleted,
			Archived:      l.Archived,
			ColumnName:    l.ColumnName,
			CountsForDone: canView,
		})
		if canView && !l.Deleted && !l.Archived {
			visible = append(visible, RoadmapNodeItemSummary{
				Number:     l.Number,
				Title:      l.Title,
				ColumnName: l.ColumnName,
			})
		}
	}
	if visible == nil {
		visible = []RoadmapNodeItemSummary{}
	}
	status := ComputeRoadmapNodeStatus(statusInputs, rec.VerifiedAt)
	verifiedAt := rec.VerifiedAt
	if status != RoadmapStatusVerified {
		verifiedAt = nil
	}
	return RoadmapNode{
		ID:          rec.ID,
		ProjectID:   rec.ProjectID,
		Title:       rec.Title,
		Description: rec.Description,
		Position:    rec.Position,
		CanvasX:     rec.CanvasX,
		CanvasY:     rec.CanvasY,
		ParentID:    rec.ParentID,
		VerifiedAt:  verifiedAt,
		Status:      status,
		Items:       visible,
		CreatedAt:   rec.CreatedAt,
		UpdatedAt:   rec.UpdatedAt,
	}, nil
}
