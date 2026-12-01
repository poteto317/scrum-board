package kanban

import "strings"

const (
	RoadmapViewMembers = "members"
	RoadmapViewPublic  = "public"
	RoadmapEditMembers = "members"
	RoadmapEditAdmins  = "admins"
)

// ProjectPatch is the JSON body for PATCH /api/projects/{id}.
type ProjectPatch struct {
	Name                *string `json:"name"`
	RoadmapView         *string `json:"roadmapView"`
	RoadmapEdit         *string `json:"roadmapEdit"`
	DrawMyMapEmbedURL   *string `json:"drawMyMapEmbedUrl"`
}

func (p ProjectPatch) Empty() bool {
	return p.Name == nil && p.RoadmapView == nil && p.RoadmapEdit == nil && p.DrawMyMapEmbedURL == nil
}

func NormalizeRoadmapView(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case RoadmapViewMembers, "":
		return RoadmapViewMembers, true
	case RoadmapViewPublic:
		return RoadmapViewPublic, true
	default:
		return "", false
	}
}

func NormalizeRoadmapEdit(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case RoadmapEditMembers, "":
		return RoadmapEditMembers, true
	case RoadmapEditAdmins:
		return RoadmapEditAdmins, true
	default:
		return "", false
	}
}

func roadmapViewDefault(raw string) string {
	v, ok := NormalizeRoadmapView(raw)
	if !ok || v == "" {
		return RoadmapViewMembers
	}
	return v
}

func roadmapEditDefault(raw string) string {
	v, ok := NormalizeRoadmapEdit(raw)
	if !ok || v == "" {
		return RoadmapEditMembers
	}
	return v
}