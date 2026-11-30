package kanban

import (
	"encoding/json"
	"net/http"
	"time"
)

func (h handler) exportRoadmapDrawMyMap(w http.ResponseWriter, r *http.Request) {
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
	edges, err := h.repo.ListRoadmapEdges(r.Context(), pid)
	if err != nil {
		failRoadmapEdge(w, err)
		return
	}
	if edges == nil {
		edges = []RoadmapNodeEdge{}
	}
	doc := BuildDrawMyMapDocument(nodes, edges)
	name := roadmapExportFilename(pid, time.Now())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", contentDispositionAttachment(name, "application/json"))
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}