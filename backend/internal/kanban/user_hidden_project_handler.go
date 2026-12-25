package kanban

import (
	"net/http"
	"slices"
)

// hiddenAmong returns which of projects the caller of r took out of the project menu.
func (h handler) hiddenAmong(r *http.Request, projects []Project) ([]int64, error) {
	ids, err := h.repo.ListHiddenProjectIDs(r.Context())
	if err != nil {
		return nil, err
	}
	out := []int64{}
	for _, id := range ids {
		if slices.ContainsFunc(projects, func(p Project) bool { return p.ID == id }) {
			out = append(out, id)
		}
	}
	return out, nil
}

func (h handler) putProjectHidden(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireUser(w, r); !ok {
		return
	}
	n, ok := projectPathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Hidden *bool `json:"hidden"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Hidden == nil {
		invalid(w, "hidden を true か false で指定してください。")
		return
	}
	if err := h.repo.SetProjectHidden(r.Context(), n, *in.Hidden); err != nil {
		failProject(w, err)
		return
	}
	reply(w, 200, map[string]bool{"hidden": *in.Hidden})
}
