package kanban

import (
	"encoding/json"
	"net/http"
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
	name := roadmapExportFilename(p.ID, h.now())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", contentDispositionAttachment(name, "application/json"))
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}

// registerRoadmapRoutes registers the roadmap embed and export routes.
func registerRoadmapRoutes(mux routeRegistrar, h handler) {
	mux.HandleFunc("GET /api/roadmap-embed", h.getRoadmapEmbed)
	mux.HandleFunc("GET /api/roadmap-export", h.exportRoadmapDrawMyMap)
}
