package kanban

// ProjectPatch is the JSON body for PATCH /api/projects/{id}.
type ProjectPatch struct {
	Name              *string  `json:"name"`
	RoadmapView       *string  `json:"roadmapView"`
	RoadmapEdit       *string  `json:"roadmapEdit"`
	DrawMyMapEmbedURL *string  `json:"drawMyMapEmbedUrl"`
	RepositoryURL     *string  `json:"repositoryUrl"`
	Platforms         []string `json:"platforms"` // nil keeps the value, [] clears it
}

func (p ProjectPatch) Empty() bool {
	return p.Name == nil && p.RoadmapView == nil && p.RoadmapEdit == nil &&
		p.DrawMyMapEmbedURL == nil && p.RepositoryURL == nil && p.Platforms == nil
}
