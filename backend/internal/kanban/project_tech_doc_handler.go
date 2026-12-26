package kanban

import (
	"errors"
	"net/http"
)

const (
	// Four full fields of emoji, or of characters JSON escapes, exceed defaultJSONBodyMaxBytes.
	techDocBodyMaxBytes = 512 * 1024

	msgTechDocFields   = "techStack、infrastructure、environments、notes と、0 以上の version をすべて指定してください。"
	msgTechDocTooLong  = "各欄は10,000文字以内で指定してください。"
	msgTechDocConflict = "ほかの人が先に保存しました。最新の内容を確かめてから、もう一度保存してください。"
)

func (h handler) getProjectTechDoc(w http.ResponseWriter, r *http.Request) {
	n, ok := projectPathID(w, r)
	if !ok {
		return
	}
	d, err := h.repo.GetProjectTechDoc(r.Context(), n)
	if err != nil {
		failProject(w, err)
		return
	}
	reply(w, 200, d)
}

func (h handler) putProjectTechDoc(w http.ResponseWriter, r *http.Request) {
	n, ok := projectPathID(w, r)
	if !ok {
		return
	}
	// Pointers: a field that is left out must not be saved as empty.
	var in struct {
		TechStack      *string `json:"techStack"`
		Infrastructure *string `json:"infrastructure"`
		Environments   *string `json:"environments"`
		Notes          *string `json:"notes"`
		Version        *int64  `json:"version"`
	}
	if !decodeWithLimit(w, r, &in, techDocBodyMaxBytes) {
		return
	}
	if in.TechStack == nil || in.Infrastructure == nil || in.Environments == nil || in.Notes == nil || in.Version == nil || *in.Version < 0 {
		invalid(w, msgTechDocFields)
		return
	}
	d := ProjectTechDoc{
		TechStack: *in.TechStack, Infrastructure: *in.Infrastructure,
		Environments: *in.Environments, Notes: *in.Notes, Version: *in.Version,
	}
	if !d.fits() {
		invalid(w, msgTechDocTooLong)
		return
	}
	saved, err := h.repo.PutProjectTechDoc(r.Context(), n, d)
	if errors.Is(err, ErrTechDocConflict) {
		reply(w, 409, map[string]any{"code": "tech_doc_conflict", "message": msgTechDocConflict, "current": saved})
		return
	}
	if err != nil {
		failProject(w, err)
		return
	}
	reply(w, 200, saved)
}
