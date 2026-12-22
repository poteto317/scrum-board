package kanban

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestCodeLineRecordsCRUDAndScope(t *testing.T) {
	r := fresh()
	p2, err := r.CreateProject(t.Context(), "他")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r)
	const path = "/api/code-line-records"
	expect := func(what string, got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: %d, want %d", what, got, want)
		}
	}

	expect("missing projectId", request(h, "GET", path, "").Code, 400)
	expect("unknown project", request(h, "GET", path+"?projectId=999", "").Code, 404)
	expect("anon list", requestAnon(h, "GET", path+"?projectId=1", "").Code, 401)
	expect("anon create", requestAnon(h, "POST", path+"?projectId=1", `{}`).Code, 401)
	expect("anon delete", requestAnon(h, "DELETE", path+"/1?projectId=1", "").Code, 401)

	w := request(h, "GET", path+"?projectId=1", "")
	expect("empty list", w.Code, 200)
	if body := w.Body.String(); body != "{\"items\":[]}\n" {
		t.Fatalf("empty body %q", body)
	}

	for _, body := range []string{
		`{"testLines":1,"branch":"main"}`,
		`{"productLines":null,"testLines":1,"branch":"main"}`,
		`{"productLines":1.5,"testLines":1,"branch":"main"}`,
		`{"productLines":"1","testLines":1,"branch":"main"}`,
	} {
		expect(body, request(h, "POST", path+"?projectId=1", body).Code, 400)
	}

	w = request(h, "POST", path+"?projectId=1",
		`{"productLines":100,"testLines":40,"branch":"main","commitSha":"abc","note":"ok"}`)
	expect("create", w.Code, 201)
	var created CodeLineRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.ProductLines != 100 || created.TestLines != 40 || created.CreatedByName != "admin" {
		t.Fatalf("created %+v", created)
	}

	expect("delete other project", request(h, "DELETE", fmt.Sprintf("%s/%d?projectId=%d", path, created.ID, p2.ID), "").Code, 404)
	expect("bad id", request(h, "DELETE", path+"/x?projectId=1", "").Code, 400)
	expect("delete", request(h, "DELETE", fmt.Sprintf("%s/%d?projectId=1", path, created.ID), "").Code, 204)
	expect("delete again", request(h, "DELETE", fmt.Sprintf("%s/%d?projectId=1", path, created.ID), "").Code, 404)
}
