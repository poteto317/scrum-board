package kanban

import (
	"encoding/json"
	"testing"
)

func TestResolveItemTemplatePlaceholders(t *testing.T) {
	if got := resolveItemTemplatePlaceholders("a{{url}}b", ""); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := resolveItemTemplatePlaceholders("{{URL}} {{ url }} {{url", ""); got != "{{URL}} {{ url }} {{url" {
		t.Fatalf("left intact: %q", got)
	}
}

func TestParseOptionalTemplateID(t *testing.T) {
	if _, set, msg := parseOptionalTemplateID(nil); set || msg != "" {
		t.Fatalf("omit: set=%v msg=%q", set, msg)
	}
	if _, set, msg := parseOptionalTemplateID(json.RawMessage("null")); set || msg == "" {
		t.Fatalf("null: set=%v msg=%q", set, msg)
	}
	if _, set, msg := parseOptionalTemplateID(json.RawMessage("0")); set || msg == "" {
		t.Fatalf("0: set=%v msg=%q", set, msg)
	}
	id, set, msg := parseOptionalTemplateID(json.RawMessage("5"))
	if !set || id != 5 || msg != "" {
		t.Fatalf("5: id=%d set=%v msg=%q", id, set, msg)
	}
}

func TestCreateItemWithTemplateID(t *testing.T) {
	r := fresh()
	r.itemTemplates = []ItemTemplate{{
		ID: 5, ProjectID: 1, Name: "バグ", TitleTemplate: "バグ: x", DescriptionTemplate: "再現\n{{url}}\n{{URL}}", Position: 0,
	}}
	r.nextItemTemplateID = 6
	h := NewHandler(r)

	w := request(h, "POST", "/api/items", `{"columnId":1,"templateId":5}`)
	if w.Code != 201 {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	var created Item
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Title != "バグ: x" || created.Description != "再現\n\n{{URL}}" {
		t.Fatalf("got title=%q desc=%q", created.Title, created.Description)
	}

	w = request(h, "POST", "/api/items", `{"columnId":1,"templateId":5,"title":"無視","description":"無視"}`)
	if w.Code != 201 {
		t.Fatalf("overwrite code=%d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Title != "バグ: x" {
		t.Fatalf("overwrite title=%q", created.Title)
	}

	w = request(h, "POST", "/api/items", `{"columnId":1,"templateId":999}`)
	if w.Code != 404 || !jsonHasMessage(w.Body.Bytes(), "テンプレートが見つかりません。") {
		t.Fatalf("missing: %d %s", w.Code, w.Body.String())
	}

	other, err := r.CreateProject(t.Context(), "他")
	if err != nil {
		t.Fatal(err)
	}
	r.itemTemplates = append(r.itemTemplates, ItemTemplate{
		ID: 7, ProjectID: other.ID, Name: "他", TitleTemplate: "他題", DescriptionTemplate: "", Position: 0,
	})
	w = request(h, "POST", "/api/items", `{"columnId":1,"templateId":7}`)
	if w.Code != 404 || !jsonHasMessage(w.Body.Bytes(), "テンプレートが見つかりません。") {
		t.Fatalf("other project: %d %s", w.Code, w.Body.String())
	}

	for _, body := range []string{
		`{"columnId":1,"templateId":0}`,
		`{"columnId":1,"templateId":null}`,
		`{"columnId":1,"templateId":-1}`,
	} {
		w = request(h, "POST", "/api/items", body)
		if w.Code != 400 {
			t.Fatalf("bad id %s → %d", body, w.Code)
		}
	}

	r.itemTemplates = append(r.itemTemplates, ItemTemplate{
		ID: 8, ProjectID: 1, Name: "空", TitleTemplate: "  ", DescriptionTemplate: "d", Position: 1,
	})
	w = request(h, "POST", "/api/items", `{"columnId":1,"templateId":8}`)
	if w.Code != 400 {
		t.Fatalf("empty title after apply: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "POST", "/api/items", `{"columnId":1,"templateId":5,"projectId":99999}`)
	if w.Code != 400 {
		t.Fatalf("bad projectId with templateId: %d %s", w.Code, w.Body.String())
	}

	w = request(h, "POST", "/api/items", `{"title":"通常","columnId":1}`)
	if w.Code != 201 {
		t.Fatalf("no templateId regression: %d", w.Code)
	}
}

func jsonHasMessage(body []byte, want string) bool {
	var m map[string]string
	if err := json.Unmarshal(body, &m); err != nil {
		return false
	}
	return m["message"] == want
}
