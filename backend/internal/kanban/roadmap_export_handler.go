package kanban

import (
	"encoding/json"
	"net/http"
	"time"
)

func (h handler) exportRoadmapDrawMyMap(w http.ResponseWriter, r *http.Request) {
	p, ok := h.requireRoadmapProjectView(w, r)
	if !ok {
		return
	}
	records, err := h.repo.ListRoadmapNodes(r.Context(), p.ID)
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
	edges, err := h.repo.ListRoadmapEdges(r.Context(), p.ID)
	if err != nil {
		fail(w, err)
		return
	}
	if edges == nil {
		edges = []RoadmapNodeEdge{}
	}
	doc := BuildDrawMyMapDocument(nodes, edges)
	name := roadmapExportFilename(p.ID, time.Now())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", contentDispositionAttachment(name, "application/json"))
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}
