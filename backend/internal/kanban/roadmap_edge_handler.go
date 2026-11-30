package kanban

import (
	"errors"
	"net/http"
)

func failRoadmapEdge(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrRoadmapEdge) {
		invalid(w, "依存線を確認してください。")
		return
	}
	if errors.Is(err, ErrNotFound) {
		failProject(w, ErrNotFound)
		return
	}
	fail(w, err)
}

func (h handler) listRoadmapEdges(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapView(w, r, pid) {
		return
	}
	edges, err := h.repo.ListRoadmapEdges(r.Context(), pid)
	if err != nil {
		failRoadmapEdge(w, err)
		return
	}
	if edges == nil {
		edges = []RoadmapNodeEdge{}
	}
	reply(w, 200, map[string][]RoadmapNodeEdge{"edges": edges})
}

func (h handler) replaceRoadmapEdges(w http.ResponseWriter, r *http.Request) {
	pid, ok := h.requireRoadmapProjectID(w, r)
	if !ok {
		return
	}
	if !h.requireRoadmapEdit(w, r, pid) {
		return
	}
	var in struct {
		Edges []RoadmapEdgeInput `json:"edges"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Edges == nil {
		invalid(w, "edges を指定してください。")
		return
	}
	edges, err := h.repo.ReplaceRoadmapEdges(r.Context(), pid, in.Edges)
	if err != nil {
		failRoadmapEdge(w, err)
		return
	}
	if edges == nil {
		edges = []RoadmapNodeEdge{}
	}
	reply(w, 200, map[string][]RoadmapNodeEdge{"edges": edges})
}
