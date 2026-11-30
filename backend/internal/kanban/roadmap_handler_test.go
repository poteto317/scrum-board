package kanban

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

func TestRoadmapNodesCRUDAndScope(t *testing.T) {
	r := fresh()
	p2, err := r.CreateProject(t.Context(), "他")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r)

	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"ノードA","description":"説明"}`)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created RoadmapNode
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.ID == 0 {
		t.Fatalf("created %+v", created)
	}
	if created.Status != RoadmapStatusIncomplete {
		t.Fatalf("new node status=%s", created.Status)
	}

	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(created.ID)+"?projectId="+itoa(p2.ID), `{"title":"盗む"}`)
	assertAPIMessage(t, w.Code, w.Body.Bytes(), 404, "ロードマップノードが見つかりません。")

	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("list: %d", w.Code)
	}
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Nodes) != 1 {
		t.Fatalf("list %+v", list.Nodes)
	}

	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(created.ID)+"?projectId=1", `{"title":"ノードB"}`)
	if w.Code != 200 {
		t.Fatalf("patch: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "DELETE", "/api/roadmap-nodes/"+itoa(created.ID)+"?projectId="+itoa(p2.ID), "")
	assertAPIMessage(t, w.Code, w.Body.Bytes(), 404, "ロードマップノードが見つかりません。")

	w = request(h, "DELETE", "/api/roadmap-nodes/"+itoa(created.ID)+"?projectId=1", "")
	if w.Code != 204 {
		t.Fatalf("delete: %d", w.Code)
	}
}

func TestRoadmapNodePatchUnknownField400(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var created RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(created.ID)+"?projectId=1", `{"title":"x","extra":1}`)
	if w.Code != 400 {
		t.Fatalf("unknown patch key: %d %s", w.Code, w.Body.String())
	}
}

func TestRoadmapReplaceItemsAndVerify(t *testing.T) {
	r := fresh()
	// Item 1 is seed in Todo (column 1); move copy to Done.
	h := NewHandler(r)
	doneCol := int64(3)
	for _, num := range []int64{1, 2} {
		w := request(h, "POST", "/api/items", `{"title":"pb`+strconv.FormatInt(num, 10)+`","description":"","columnId":1}`)
		if w.Code != 201 {
			t.Fatalf("create item: %d %s", w.Code, w.Body.String())
		}
	}
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"機能","description":""}`)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var node RoadmapNode
	if err := json.Unmarshal(w.Body.Bytes(), &node); err != nil {
		t.Fatal(err)
	}

	w = request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[999]}`)
	if w.Code != 400 {
		t.Fatalf("bad number: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1,2]}`)
	if w.Code != 200 {
		t.Fatalf("put items: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "POST", "/api/roadmap-nodes/"+itoa(node.ID)+"/verify?projectId=1", "")
	assertAPIMessage(t, w.Code, w.Body.Bytes(), 409, "紐づくPBIがすべてDoneになるまで動作確認できません。")

	_, _ = r.UpdateItem(t.Context(), 1, ItemPatch{ColumnID: &doneCol})
	_, _ = r.UpdateItem(t.Context(), 2, ItemPatch{ColumnID: &doneCol})

	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if len(list.Nodes) != 1 || list.Nodes[0].Status != RoadmapStatusItemsDone {
		t.Fatalf("status before verify: %+v", list.Nodes[0])
	}

	w = request(h, "POST", "/api/roadmap-nodes/"+itoa(node.ID)+"/verify?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("verify: %d %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if node.Status != RoadmapStatusVerified || node.VerifiedAt == nil {
		t.Fatalf("verified %+v", node)
	}

	todoCol := int64(1)
	_, _ = r.UpdateItem(t.Context(), 1, ItemPatch{ColumnID: &todoCol})
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if list.Nodes[0].Status != RoadmapStatusIncomplete || list.Nodes[0].VerifiedAt != nil {
		t.Fatalf("after column change: %+v", list.Nodes[0])
	}
}

func TestRoadmapDoneOnlyNotClose(t *testing.T) {
	r := fresh()
	r.columns = append(r.columns, Column{ID: 4, Name: "Close", Position: 3})
	h := NewHandler(r)
	closeCol := int64(4)
	if w := request(h, "POST", "/api/items", `{"title":"one","description":"","columnId":1}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	w = request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1]}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	_, _ = r.UpdateItem(t.Context(), 1, ItemPatch{ColumnID: &closeCol})
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if list.Nodes[0].Status != RoadmapStatusIncomplete {
		t.Fatalf("Close must be incomplete, got %s", list.Nodes[0].Status)
	}
}

func TestComputeRoadmapNodeStatusDoneOnly(t *testing.T) {
	inputs := []RoadmapStatusInput{{
		HasLink: true, ColumnName: "Close", CountsForDone: true,
	}}
	if s := ComputeRoadmapNodeStatus(inputs, nil); s != RoadmapStatusIncomplete {
		t.Fatalf("Close: %s", s)
	}
	inputs[0].ColumnName = "Done"
	if s := ComputeRoadmapNodeStatus(inputs, nil); s != RoadmapStatusItemsDone {
		t.Fatalf("Done: %s", s)
	}
}

func TestRoadmapDeleteProjectCleansNodes(t *testing.T) {
	r := fresh()
	p2, err := r.CreateProject(t.Context(), "一時")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r)
	w := request(h, "POST", "/api/roadmap-nodes?projectId="+itoa(p2.ID), `{"title":"n","description":""}`)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if err := r.DeleteProject(t.Context(), p2.ID); err != nil {
		t.Fatal(err)
	}
	for _, n := range r.roadmapNodes {
		if n.ProjectID == p2.ID || n.ID == node.ID {
			t.Fatalf("orphan node: %+v", n)
		}
	}
	if _, ok := r.roadmapNodeItems[node.ID]; ok {
		t.Fatal("orphan links")
	}
}

func TestRoadmapArchivedItemHiddenFromChips(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	if w := request(h, "POST", "/api/items", `{"title":"a","description":"","columnId":1}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if w := request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1]}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	c := r.cards[1]
	archivedAt := time.Now().UTC()
	c.ArchivedAt = &archivedAt
	r.cards[1] = c
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if len(list.Nodes[0].Items) != 0 {
		t.Fatalf("archived should be hidden: %+v", list.Nodes[0].Items)
	}
	if list.Nodes[0].Status != RoadmapStatusIncomplete {
		t.Fatalf("status=%s", list.Nodes[0].Status)
	}
}

func TestRoadmapACLHidesRestrictedChips(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	hash, _ := HashPassword("x")
	r.users = append(r.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	r.putSession(Session{ID: "mem-sess", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)})

	if w := request(h, "POST", "/api/items", `{"title":"open","description":"","columnId":1}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	if w := request(h, "POST", "/api/items", `{"title":"secret-title","description":"","columnId":3}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	secret := r.cards[2]
	secret.ViewAccess = ViewAccessRestricted
	secret.EditAccess = EditAccessRestricted
	r.cards[2] = secret
	r.aclEntries[2] = ItemACL{ViewUserIDs: []int64{1}, EditUserIDs: []int64{1}}

	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if w := request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1,2]}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}

	w = requestWithCookie(h, "GET", "/api/roadmap-nodes?projectId=1", "", "mem-sess")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if len(list.Nodes) != 1 {
		t.Fatalf("nodes=%d", len(list.Nodes))
	}
	if len(list.Nodes[0].Items) != 1 || list.Nodes[0].Items[0].Title != "open" {
		t.Fatalf("chips %+v", list.Nodes[0].Items)
	}
	if list.Nodes[0].Status != RoadmapStatusIncomplete {
		t.Fatalf("restricted Done must not count: %s", list.Nodes[0].Status)
	}
	for _, it := range list.Nodes[0].Items {
		if it.Title == "secret-title" {
			t.Fatal("secret title leaked")
		}
	}
}

func TestRoadmapReorderClearsVerifiedOnlyAcrossColumns(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	doneCol := int64(3)
	for i := 0; i < 2; i++ {
		if w := request(h, "POST", "/api/items", `{"title":"p","description":"","columnId":1}`); w.Code != 201 {
			t.Fatal(w.Body.String())
		}
	}
	_, _ = r.UpdateItem(t.Context(), 1, ItemPatch{ColumnID: &doneCol})
	_, _ = r.UpdateItem(t.Context(), 2, ItemPatch{ColumnID: &doneCol})

	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if w := request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1,2]}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := request(h, "POST", "/api/roadmap-nodes/"+itoa(node.ID)+"/verify?projectId=1", ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}

	if _, err := r.ReorderItems(t.Context(), []ItemColumnOrder{{ColumnID: 3, ItemIDs: []int64{2, 1}}}); err != nil {
		t.Fatal(err)
	}
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if list.Nodes[0].Status != RoadmapStatusVerified || list.Nodes[0].VerifiedAt == nil {
		t.Fatalf("same-column reorder must keep verified: %+v", list.Nodes[0])
	}

	todoCol := int64(1)
	board, _ := r.Board(t.Context())
	todoIDs := []int64{}
	doneIDs := []int64{}
	for _, c := range board.Items {
		if c.ColumnID == 1 {
			todoIDs = append(todoIDs, c.ID)
		}
		if c.ColumnID == 3 {
			doneIDs = append(doneIDs, c.ID)
		}
	}
	// Move item 1 from Done to Todo via reorder (column change).
	doneWithout1 := make([]int64, 0, len(doneIDs))
	for _, id := range doneIDs {
		if id != 1 {
			doneWithout1 = append(doneWithout1, id)
		}
	}
	orders := []ItemColumnOrder{
		{ColumnID: 1, ItemIDs: append(append([]int64{}, todoIDs...), 1)},
		{ColumnID: 3, ItemIDs: doneWithout1},
	}
	_ = todoCol
	if _, err := r.ReorderItems(t.Context(), orders); err != nil {
		t.Fatal(err)
	}
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	list = struct {
		Nodes []RoadmapNode `json:"nodes"`
	}{}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if list.Nodes[0].Status != RoadmapStatusIncomplete || list.Nodes[0].VerifiedAt != nil {
		t.Fatalf("cross-column reorder must clear verified: %+v", list.Nodes[0])
	}
	if r.roadmapNodes[0].VerifiedAt != nil {
		t.Fatal("persisted verified_at must clear on cross-column reorder")
	}
}

func TestRoadmapDeleteItemDropsLinksAndVerified(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	doneCol := int64(3)
	if w := request(h, "POST", "/api/items", `{"title":"a","description":"","columnId":1}`); w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	_, _ = r.UpdateItem(t.Context(), 1, ItemPatch{ColumnID: &doneCol})
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"n","description":""}`)
	var node RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &node)
	if w := request(h, "PUT", "/api/roadmap-nodes/"+itoa(node.ID)+"/items?projectId=1", `{"itemNumbers":[1]}`); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := request(h, "POST", "/api/roadmap-nodes/"+itoa(node.ID)+"/verify?projectId=1", ""); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if err := r.DeleteItem(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if len(list.Nodes[0].Items) != 0 {
		t.Fatalf("link should be dropped: %+v", list.Nodes[0].Items)
	}
	if list.Nodes[0].Status != RoadmapStatusIncomplete || list.Nodes[0].VerifiedAt != nil {
		t.Fatalf("after delete: %+v", list.Nodes[0])
	}
}

func TestRoadmapCanvasCoordinatesAndParent(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"親","description":""}`)
	var parent RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &parent)
	w = request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"子","description":""}`)
	var child RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &child)
	w = request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"孫候補","description":""}`)
	var grand RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &grand)

	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(parent.ID)+"?projectId=1", `{"canvasX":10,"canvasY":20}`)
	if w.Code != 200 {
		t.Fatalf("patch coords: %d %s", w.Code, w.Body.String())
	}
	_ = json.Unmarshal(w.Body.Bytes(), &parent)
	if parent.CanvasX != 10 || parent.CanvasY != 20 {
		t.Fatalf("coords %+v", parent)
	}

	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(child.ID)+"?projectId=1", `{"parentId":`+itoa(parent.ID)+`}`)
	if w.Code != 200 {
		t.Fatalf("set parent: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(grand.ID)+"?projectId=1", `{"parentId":`+itoa(child.ID)+`}`)
	if w.Code != 400 {
		t.Fatalf("second-level parent: %d %s", w.Code, w.Body.String())
	}
	// parent already has a child → cannot become someone else's child (would create depth 3)
	w = request(h, "PATCH", "/api/roadmap-nodes/"+itoa(parent.ID)+"?projectId=1", `{"parentId":`+itoa(grand.ID)+`}`)
	if w.Code != 400 {
		t.Fatalf("parent-with-children under another root: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	var list struct {
		Nodes []RoadmapNode `json:"nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var gotChild *RoadmapNode
	for i := range list.Nodes {
		if list.Nodes[i].ID == child.ID {
			gotChild = &list.Nodes[i]
			break
		}
	}
	if gotChild == nil || gotChild.ParentID == nil || *gotChild.ParentID != parent.ID {
		t.Fatalf("child parent %+v", gotChild)
	}

	w = request(h, "DELETE", "/api/roadmap-nodes/"+itoa(parent.ID)+"?projectId=1", "")
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	w = request(h, "GET", "/api/roadmap-nodes?projectId=1", "")
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	for _, n := range list.Nodes {
		if n.ID == child.ID && n.ParentID != nil {
			t.Fatalf("parent cleared: %+v", n)
		}
	}
}

func TestRoadmapEdgesReplaceAndValidation(t *testing.T) {
	r := fresh()
	p2, _ := r.CreateProject(t.Context(), "他")
	h := NewHandler(r)
	w := request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"A","description":""}`)
	var a RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &a)
	w = request(h, "POST", "/api/roadmap-nodes?projectId=1", `{"title":"B","description":""}`)
	var b RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &b)

	w = requestAnon(h, "GET", "/api/roadmap-edges?projectId=1", "")
	if w.Code != 401 {
		t.Fatalf("unauth edges GET: %d", w.Code)
	}
	w = requestAnon(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[]}`)
	if w.Code != 401 {
		t.Fatalf("unauth edges PUT: %d", w.Code)
	}

	w = request(h, "GET", "/api/roadmap-edges?projectId=1", "")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(b.ID)+`}]}`)
	if w.Code != 200 {
		t.Fatalf("put edges: %d %s", w.Code, w.Body.String())
	}
	var edgeList struct {
		Edges []RoadmapNodeEdge `json:"edges"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &edgeList)
	if len(edgeList.Edges) != 1 || edgeList.Edges[0].FromNodeID != a.ID {
		t.Fatalf("edges %+v", edgeList.Edges)
	}

	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(a.ID)+`}]}`)
	if w.Code != 400 {
		t.Fatalf("self loop: %d", w.Code)
	}
	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(b.ID)+`},{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(b.ID)+`}]}`)
	if w.Code != 400 {
		t.Fatalf("dup: %d", w.Code)
	}
	w = request(h, "PUT", "/api/roadmap-edges?projectId=999", `{"edges":[]}`)
	if w.Code != 404 {
		t.Fatalf("missing project: %d", w.Code)
	}
	w = request(h, "GET", "/api/roadmap-edges", "")
	if w.Code != 400 {
		t.Fatalf("missing projectId: %d", w.Code)
	}

	_ = p2
	w = request(h, "POST", "/api/roadmap-nodes?projectId="+itoa(p2.ID), `{"title":"他","description":""}`)
	var other RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &other)
	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(other.ID)+`}]}`)
	if w.Code != 400 {
		t.Fatalf("cross project: %d", w.Code)
	}

	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[]}`)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	w = request(h, "GET", "/api/roadmap-edges?projectId=1", "")
	_ = json.Unmarshal(w.Body.Bytes(), &edgeList)
	if len(edgeList.Edges) != 0 {
		t.Fatalf("clear edges %+v", edgeList.Edges)
	}

	w = request(h, "PUT", "/api/roadmap-edges?projectId=1", `{"edges":[{"fromNodeId":`+itoa(a.ID)+`,"toNodeId":`+itoa(b.ID)+`}]}`)
	w = request(h, "DELETE", "/api/roadmap-nodes/"+itoa(a.ID)+"?projectId=1", "")
	w = request(h, "GET", "/api/roadmap-edges?projectId=1", "")
	_ = json.Unmarshal(w.Body.Bytes(), &edgeList)
	if len(edgeList.Edges) != 0 {
		t.Fatalf("edges after node delete %+v", edgeList.Edges)
	}
}

func TestRoadmapDeleteProjectCleansEdges(t *testing.T) {
	r := fresh()
	p2, _ := r.CreateProject(t.Context(), "一時")
	h := NewHandler(r)
	w := request(h, "POST", "/api/roadmap-nodes?projectId="+itoa(p2.ID), `{"title":"n1","description":""}`)
	var n1 RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &n1)
	w = request(h, "POST", "/api/roadmap-nodes?projectId="+itoa(p2.ID), `{"title":"n2","description":""}`)
	var n2 RoadmapNode
	_ = json.Unmarshal(w.Body.Bytes(), &n2)
	w = request(h, "PUT", "/api/roadmap-edges?projectId="+itoa(p2.ID), `{"edges":[{"fromNodeId":`+itoa(n1.ID)+`,"toNodeId":`+itoa(n2.ID)+`}]}`)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if err := r.DeleteProject(t.Context(), p2.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.roadmapEdges) != 0 {
		t.Fatalf("orphan edges: %+v", r.roadmapEdges)
	}
}