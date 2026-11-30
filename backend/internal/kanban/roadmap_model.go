package kanban

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxRoadmapNodeTitle       = 200
	maxRoadmapNodeDescription = 10000
)

type RoadmapNodeStatus string

const (
	RoadmapStatusIncomplete RoadmapNodeStatus = "incomplete"
	RoadmapStatusItemsDone  RoadmapNodeStatus = "items_done"
	RoadmapStatusVerified   RoadmapNodeStatus = "verified"
)

type RoadmapNode struct {
	ID          int64                   `json:"id"`
	ProjectID   int64                   `json:"projectId"`
	Title       string                  `json:"title"`
	Description string                  `json:"description"`
	Position    int                     `json:"position"`
	CanvasX     int                     `json:"canvasX"`
	CanvasY     int                     `json:"canvasY"`
	ParentID    *int64                  `json:"parentId"`
	VerifiedAt  *time.Time              `json:"verifiedAt,omitempty"`
	Status      RoadmapNodeStatus       `json:"status"`
	Items       []RoadmapNodeItemSummary `json:"items"`
	CreatedAt   time.Time               `json:"createdAt"`
	UpdatedAt   time.Time               `json:"updatedAt"`
}

type RoadmapNodeItemSummary struct {
	Number     int64  `json:"number"`
	Title      string `json:"title"`
	ColumnName string `json:"columnName"`
}

// RoadmapNodeRecord is persisted node metadata (no computed status/items).
type RoadmapNodeRecord struct {
	ID          int64
	ProjectID   int64
	Title       string
	Description string
	Position    int
	CanvasX     int
	CanvasY     int
	ParentID    *int64
	VerifiedAt  *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type RoadmapNodeEdge struct {
	ID         int64 `json:"id"`
	FromNodeID int64 `json:"fromNodeId"`
	ToNodeID   int64 `json:"toNodeId"`
}

type RoadmapEdgeInput struct {
	FromNodeID int64 `json:"fromNodeId"`
	ToNodeID   int64 `json:"toNodeId"`
}

// RoadmapItemLink is one association with fields needed for status / list enrichment.
type RoadmapItemLink struct {
	ItemID     int64
	Number     int64
	Title      string
	ColumnName string
	ProjectID  int64
	Deleted    bool
	Archived   bool
}

type RoadmapNodeInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type RoadmapNodePatch struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	Position    *int    `json:"position"`
	CanvasX     *int    `json:"canvasX"`
	CanvasY     *int    `json:"canvasY"`
	ParentID    *int64  `json:"parentId"`
	ClearParent bool
}

func NormalizeRoadmapNodeTitle(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	value := strings.TrimSpace(raw)
	if value == "" || utf8.RuneCountInString(value) > maxRoadmapNodeTitle {
		return "", false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return value, true
}

func NormalizeRoadmapNodeDescription(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	if utf8.RuneCountInString(raw) > maxRoadmapNodeDescription {
		return "", false
	}
	for _, r := range raw {
		if unicode.IsControl(r) && r != '\n' && r != '\r' {
			return "", false
		}
	}
	return raw, true
}