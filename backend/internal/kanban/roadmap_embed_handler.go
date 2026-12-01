package kanban

import (
	"errors"
	"net/http"
)

func (h handler) getRoadmapEmbed(w http.ResponseWriter, r *http.Request) {
	p, ok := h.requireRoadmapProjectView(w, r)
	if !ok {
		return
	}
	embedURL, err := h.repo.GetProjectDrawMyMapEmbedURL(r.Context(), p.ID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			failProject(w, err)
			return
		}
		fail(w, err)
		return
	}
	reply(w, 200, map[string]*string{"embedUrl": sanitizeStoredDrawMyMapEmbedURL(embedURL)})
}
