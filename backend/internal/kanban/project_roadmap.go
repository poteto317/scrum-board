package kanban

import "strings"

const (
	RoadmapViewMembers = "members"
	RoadmapViewPublic  = "public"
	RoadmapEditMembers = "members"
	RoadmapEditAdmins  = "admins"
)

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