package kanban

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	drawMyMapVersion      = 3
	drawMyMapLayoutMode   = "manual"
	drawMyMapNodeWidth    = 180
	drawMyMapNodeHeight   = 72
	drawMyMapImportance   = "medium"
	drawMyMapRelationKind = "dependency"
)

func roadmapExportFilename(projectID int64, now time.Time) string {
	utc := now.UTC()
	ymd := fmt.Sprintf("%04d%02d%02d", utc.Year(), int(utc.Month()), utc.Day())
	return fmt.Sprintf("roadmap-%d-%s.json", projectID, ymd)
}

// DrawMyMapDocument is draw-my-map MapDocumentV3 (exported JSON body).
type DrawMyMapDocument struct {
	Version    int                  `json:"version"`
	LayoutMode string               `json:"layoutMode"`
	Nodes      []DrawMyMapNode      `json:"nodes"`
	Relations  []DrawMyMapRelation  `json:"relations"`
}

type DrawMyMapNode struct {
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	X          int    `json:"x"`
	Y          int    `json:"y"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Importance string `json:"importance"`
	ParentID   *int64 `json:"parentId"`
	Note       string `json:"note"`
}

type DrawMyMapRelation struct {
	ID       int64  `json:"id"`
	FromID   int64  `json:"fromId"`
	ToID     int64  `json:"toId"`
	Kind     string `json:"kind"`
	Directed bool   `json:"directed"`
}

// BuildDrawMyMapDocument maps enriched roadmap nodes and edges to MapDocumentV3.
func BuildDrawMyMapDocument(nodes []RoadmapNode, edges []RoadmapNodeEdge) DrawMyMapDocument {
	outNodes := make([]DrawMyMapNode, 0, len(nodes))
	var maxNodeID int64
	for _, n := range nodes {
		if n.ID > maxNodeID {
			maxNodeID = n.ID
		}
		outNodes = append(outNodes, DrawMyMapNode{
			ID:         n.ID,
			Label:      n.Title,
			X:          n.CanvasX,
			Y:          n.CanvasY,
			Width:      drawMyMapNodeWidth,
			Height:     drawMyMapNodeHeight,
			Importance: drawMyMapImportance,
			ParentID:   n.ParentID,
			Note:       buildDrawMyMapNote(n),
		})
	}
	sortedEdges := append([]RoadmapNodeEdge(nil), edges...)
	sort.Slice(sortedEdges, func(i, j int) bool {
		if sortedEdges[i].FromNodeID != sortedEdges[j].FromNodeID {
			return sortedEdges[i].FromNodeID < sortedEdges[j].FromNodeID
		}
		return sortedEdges[i].ToNodeID < sortedEdges[j].ToNodeID
	})
	relations := make([]DrawMyMapRelation, 0, len(sortedEdges))
	nextRelID := maxNodeID + 1
	for _, e := range sortedEdges {
		relations = append(relations, DrawMyMapRelation{
			ID:       nextRelID,
			FromID:   e.FromNodeID,
			ToID:     e.ToNodeID,
			Kind:     drawMyMapRelationKind,
			Directed: true,
		})
		nextRelID++
	}
	return DrawMyMapDocument{
		Version:    drawMyMapVersion,
		LayoutMode: drawMyMapLayoutMode,
		Nodes:      outNodes,
		Relations:  relations,
	}
}

func buildDrawMyMapNote(n RoadmapNode) string {
	var b strings.Builder
	fmt.Fprintf(&b, "status: %s", n.Status)
	for _, it := range n.Items {
		fmt.Fprintf(&b, "\n#%d %s (%s)", it.Number, it.Title, it.ColumnName)
	}
	if n.Status == RoadmapStatusVerified && n.VerifiedAt != nil {
		fmt.Fprintf(&b, "\nverifiedAt: %s", n.VerifiedAt.UTC().Format(time.RFC3339))
	}
	return b.String()
}