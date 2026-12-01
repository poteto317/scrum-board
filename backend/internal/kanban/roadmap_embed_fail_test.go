package kanban

import (
	"errors"
	"testing"
)

func TestRoadmapEmbedMissingAndBadProjectID(t *testing.T) {
	h := NewHandler(fresh())
	if w := request(h, "GET", "/api/roadmap-embed", ""); w.Code != 400 {
		t.Fatalf("missing projectId want 400 got=%d %s", w.Code, w.Body)
	}
	if w := request(h, "GET", "/api/roadmap-embed?projectId=abc", ""); w.Code != 400 {
		t.Fatalf("bad projectId want 400 got=%d %s", w.Code, w.Body)
	}
	if w := request(h, "GET", "/api/roadmap-embed?projectId=0", ""); w.Code != 400 {
		t.Fatalf("projectId=0 want 400 got=%d %s", w.Code, w.Body)
	}
	if w := request(h, "GET", "/api/roadmap-embed?projectId=-1", ""); w.Code != 400 {
		t.Fatalf("projectId=-1 want 400 got=%d %s", w.Code, w.Body)
	}
	if w := request(h, "GET", "/api/roadmap-embed?projectId=99999", ""); w.Code != 404 {
		t.Fatalf("missing project want 404 got=%d %s", w.Code, w.Body)
	}
}

func TestRoadmapEmbedGetProjectFail(t *testing.T) {
	repo := fresh()
	repo.getProjectFail = errors.New("project load boom")
	h := NewHandler(repo)
	w := request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code < 500 {
		t.Fatalf("want 5xx got=%d %s", w.Code, w.Body)
	}
}

func TestRoadmapEmbedGetURLFail(t *testing.T) {
	repo := fresh()
	repo.getDrawMyMapEmbedFail = errors.New("embed url boom")
	h := NewHandler(repo)
	w := request(h, "GET", "/api/roadmap-embed?projectId=1", "")
	if w.Code < 500 {
		t.Fatalf("want 5xx got=%d %s", w.Code, w.Body)
	}
}
