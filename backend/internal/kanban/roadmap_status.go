package kanban

import "time"

// isRoadmapDoneColumnName is narrower than finished: a Close item does not reach an objective.
func isRoadmapDoneColumnName(name string) bool {
	return columnRole(name) == ColumnRoleDone
}

// RoadmapStatusInput is one linked item for status (viewer-specific masking via CountsForDone).
type RoadmapStatusInput struct {
	HasLink        bool
	Trashed        bool
	Archived       bool
	ColumnName     string
	CountsForDone  bool // false when ACL-hidden for GET responses
}

// ComputeRoadmapNodeStatus derives display status from linked items and verifiedAt.
// For verify (server objective), pass CountsForDone=true for every non-trashed, non-archived link.
// For GET with ACL, set CountsForDone=false on items the viewer cannot see.
func ComputeRoadmapNodeStatus(inputs []RoadmapStatusInput, verifiedAt *time.Time) RoadmapNodeStatus {
	if len(inputs) == 0 {
		return RoadmapStatusIncomplete
	}
	allDone := true
	for _, in := range inputs {
		if !in.HasLink {
			continue
		}
		if in.Trashed || in.Archived || !in.CountsForDone || !isRoadmapDoneColumnName(in.ColumnName) {
			allDone = false
			break
		}
	}
	if !allDone {
		return RoadmapStatusIncomplete
	}
	if verifiedAt != nil {
		return RoadmapStatusVerified
	}
	return RoadmapStatusItemsDone
}

// ObjectiveRoadmapItemsDone is true when every linked, non-trashed, non-archived item is in Done.
func ObjectiveRoadmapItemsDone(inputs []RoadmapStatusInput) bool {
	return ComputeRoadmapNodeStatus(inputs, nil) == RoadmapStatusItemsDone
}