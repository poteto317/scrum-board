package kanban

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCoverageRecordsCRUDAndScope(t *testing.T) {
	r := fresh()
	p2, err := r.CreateProject(t.Context(), "他")
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(r)

	w := request(h, "GET", "/api/coverage-records", "")
	if w.Code != 400 {
		t.Fatalf("missing projectId: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/coverage-records?projectId=999", "")
	if w.Code != 404 {
		t.Fatalf("missing project: %d", w.Code)
	}
	w = requestAnon(h, "GET", "/api/coverage-records?projectId=1", "")
	if w.Code != 401 {
		t.Fatalf("anon list: %d", w.Code)
	}

	w = request(h, "GET", "/api/coverage-records?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("empty list: %d %s", w.Code, w.Body.String())
	}
	var listed struct {
		Items []CoverageRecord `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || len(listed.Items) != 0 {
		t.Fatalf("empty %+v err=%v", listed.Items, err)
	}

	w = request(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":88.5,"branch":"main","commitSha":"abc","note":"ok"}`)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.ProjectID != 1 || created.Percent != 88.5 ||
		created.Branch != "main" || created.CommitSha != "abc" || created.Note != "ok" ||
		created.CreatedByUserID != 1 || created.CreatedByName != "admin" ||
		created.Packages == nil || len(created.Packages) != 0 || created.PackageCount != 0 {
		t.Fatalf("created %+v", created)
	}

	w = request(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":70,"branch":"feat","packages":[{"name":"pkg/a","percent":80.5}]}`)
	if w.Code != 201 {
		t.Fatalf("create with packages: %d %s", w.Code, w.Body.String())
	}
	var withPkgs CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &withPkgs); err != nil {
		t.Fatal(err)
	}
	if len(withPkgs.Packages) != 1 || withPkgs.Packages[0].Name != "pkg/a" || withPkgs.Packages[0].Percent != 80.5 ||
		withPkgs.PackageCount != 1 {
		t.Fatalf("packages %+v count=%d", withPkgs.Packages, withPkgs.PackageCount)
	}

	w = request(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":60,"branch":"main","packages":[{"name":"pkg/a/x.go","percent":50,"kind":"file"},{"name":"pkg/a","percent":40,"kind":null},{"name":"ui/board","percent":30,"kind":"component"}]}`)
	if w.Code != 201 {
		t.Fatalf("create with kinds: %d %s", w.Code, w.Body.String())
	}
	var withKinds CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &withKinds); err != nil {
		t.Fatal(err)
	}
	if len(withKinds.Packages) != 3 || withKinds.Packages[0].Kind != "file" ||
		withKinds.Packages[1].Kind != "directory" || withKinds.Packages[2].Kind != "component" {
		t.Fatalf("kinds %+v", withKinds.Packages)
	}
	if withPkgs.Packages[0].Kind != "directory" {
		t.Fatalf("omitted kind %+v", withPkgs.Packages)
	}
	w = request(h, "DELETE", "/api/coverage-records/"+itoa(withKinds.ID)+"?projectId=1", "")
	if w.Code != 204 {
		t.Fatalf("delete kinds record: %d", w.Code)
	}

	w = request(h, "POST", "/api/coverage-records?projectId=1", `{"branch":"main"}`)
	if w.Code != 400 {
		t.Fatalf("missing percent: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "POST", "/api/coverage-records?projectId=1", `{"percent":101,"branch":"main"}`)
	if w.Code != 400 {
		t.Fatalf("percent high: %d", w.Code)
	}
	w = request(h, "POST", "/api/coverage-records?projectId=1", `{"percent":0,"branch":""}`)
	if w.Code != 400 {
		t.Fatalf("empty branch: %d", w.Code)
	}

	w = request(h, "GET", "/api/coverage-records?projectId=1", "")
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || len(listed.Items) != 2 {
		t.Fatalf("list after create %+v", listed.Items)
	}
	if listed.Items[0].Packages == nil || listed.Items[1].Packages == nil {
		t.Fatalf("list packages nil %+v", listed.Items)
	}
	for _, row := range listed.Items {
		if len(row.Packages) != 0 {
			t.Fatalf("list must omit packages payload %+v", row)
		}
	}
	byID := map[int64]CoverageRecord{}
	for _, row := range listed.Items {
		byID[row.ID] = row
	}
	if byID[withPkgs.ID].PackageCount != 1 || byID[created.ID].PackageCount != 0 {
		t.Fatalf("list packageCount %+v", listed.Items)
	}
	w = requestAnon(h, "GET", "/api/coverage-records/"+itoa(withPkgs.ID)+"?projectId=1", "")
	if w.Code != 401 {
		t.Fatalf("anon get: %d", w.Code)
	}
	w = request(h, "GET", "/api/coverage-records/"+itoa(withPkgs.ID)+"?projectId=1", "")
	if w.Code != 200 {
		t.Fatalf("get detail: %d %s", w.Code, w.Body.String())
	}
	var detail CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Packages) != 1 || detail.PackageCount != 1 || detail.Packages[0].Name != "pkg/a" {
		t.Fatalf("detail %+v", detail)
	}
	w = request(h, "GET", "/api/coverage-records/"+itoa(withPkgs.ID)+"?projectId="+itoa(p2.ID), "")
	if w.Code != 404 {
		t.Fatalf("get wrong project: %d", w.Code)
	}
	w = request(h, "GET", "/api/coverage-records/999999?projectId=1", "")
	if w.Code != 404 {
		t.Fatalf("get missing: %d", w.Code)
	}

	w = request(h, "DELETE", "/api/coverage-records/"+itoa(withPkgs.ID)+"?projectId=1", "")
	if w.Code != 204 {
		t.Fatalf("delete packages record: %d", w.Code)
	}
	w = request(h, "DELETE", "/api/coverage-records/"+itoa(created.ID)+"?projectId="+itoa(p2.ID), "")
	if w.Code != 404 {
		t.Fatalf("delete wrong project: %d", w.Code)
	}
	w = request(h, "DELETE", "/api/coverage-records/"+itoa(created.ID)+"?projectId=1", "")
	if w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/coverage-records?projectId=1", "")
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || len(listed.Items) != 0 {
		t.Fatalf("after delete %+v", listed.Items)
	}
}

func TestCoverageRecordsMemberCanMutate(t *testing.T) {
	r := fresh()
	memberHash, err := HashPassword("member-pass")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	r.users = append(r.users, User{
		ID: 2, LoginName: "member", DisplayName: "Member User",
		PasswordHash: memberHash, Role: RoleMember,
	})
	r.putSession(Session{ID: "member-session", UserID: 2, ExpiresAt: now.Add(time.Hour), CreatedAt: now})
	h := NewHandler(r)

	w := requestWithCookie(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":50,"branch":"develop"}`, "member-session")
	if w.Code != 201 {
		t.Fatalf("member create: %d %s", w.Code, w.Body.String())
	}
	var created CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.CreatedByName != "Member User" {
		t.Fatalf("created %+v", created)
	}
	w = requestWithCookie(h, "DELETE", "/api/coverage-records/"+itoa(created.ID)+"?projectId=1", "", "member-session")
	if w.Code != 204 {
		t.Fatalf("member delete: %d", w.Code)
	}
}

func TestCoverageRecordValidationBoundaries(t *testing.T) {
	r := fresh()
	h := NewHandler(r)
	for _, body := range []string{
		`{"percent":-0.1,"branch":"main"}`,
		`{"percent":100.05,"branch":"main"}`,
	} {
		w := request(h, "POST", "/api/coverage-records?projectId=1", body)
		if w.Code != 400 {
			t.Fatalf("body %s: %d", body, w.Code)
		}
	}
	longBranch := `{"percent":100,"branch":"` + strings.Repeat("b", 201) + `"}`
	w := request(h, "POST", "/api/coverage-records?projectId=1", longBranch)
	if w.Code != 400 {
		t.Fatalf("branch len: %d", w.Code)
	}
	w = request(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":0,"branch":"min","commitSha":"","note":""}`)
	if w.Code != 201 {
		t.Fatalf("zero percent: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":100,"branch":"max"}`)
	if w.Code != 201 {
		t.Fatalf("max percent: %d", w.Code)
	}
	for _, bad := range []string{`""`, `"  "`, `"File"`, `"dir"`} {
		w = request(h, "POST", "/api/coverage-records?projectId=1",
			`{"percent":1,"branch":"main","packages":[{"name":"a","percent":1,"kind":`+bad+`}]}`)
		if w.Code != 400 {
			t.Fatalf("kind %s: %d %s", bad, w.Code, w.Body.String())
		}
	}
	w = request(h, "POST", "/api/coverage-records?projectId=1",
		`{"percent":1,"branch":"main","packages":[{"name":"a","percent":1,"kind":" component "}]}`)
	if w.Code != 201 || !strings.Contains(w.Body.String(), `"kind":"component"`) {
		t.Fatalf("trimmed kind: %d %s", w.Code, w.Body.String())
	}
}

func TestCoverageRecordsPackageLimit(t *testing.T) {
	h := NewHandler(fresh())
	packagesJSON := func(n int) string {
		var b strings.Builder
		b.WriteString(`{"percent":50,"branch":"main","packages":[`)
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"name":"pkg/%d.go","percent":1,"kind":"file"}`, i)
		}
		b.WriteString(`]}`)
		return b.String()
	}
	w := request(h, "POST", "/api/coverage-records?projectId=1", packagesJSON(500))
	if w.Code != 201 {
		t.Fatalf("500 packages: %d %s", w.Code, w.Body.String())
	}
	w = request(h, "GET", "/api/coverage-records?projectId=1", "")
	var listed struct {
		Items []CoverageRecord `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil || len(listed.Items) != 1 ||
		len(listed.Items[0].Packages) != 0 || listed.Items[0].PackageCount != 500 {
		t.Fatalf("list 500 packages: %v items=%+v", err, listed.Items)
	}
	w = request(h, "GET", "/api/coverage-records/"+itoa(listed.Items[0].ID)+"?projectId=1", "")
	var detail CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil || w.Code != 200 ||
		len(detail.Packages) != 500 || detail.PackageCount != 500 {
		t.Fatalf("detail 500: %d %v len=%d", w.Code, err, len(detail.Packages))
	}
	w = request(h, "POST", "/api/coverage-records?projectId=1", packagesJSON(501))
	if w.Code != 400 {
		t.Fatalf("501 packages: %d %s", w.Code, w.Body.String())
	}
}

func TestCoverageRecordsAcceptMaxSizedBreakdown(t *testing.T) {
	h := NewHandler(fresh())
	for _, base := range []string{"a", "あ", "😀"} {
		var b strings.Builder
		b.WriteString(`{"percent":50,"branch":"main","note":"` + strings.Repeat("め", maxCoverageNote) + `","packages":[`)
		for i := 0; i < maxCoveragePackageCount; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			prefix := fmt.Sprintf("%03d", i)
			name := prefix + strings.Repeat(base, maxCoveragePackageName-len(prefix))
			fmt.Fprintf(&b, `{"name":%q,"percent":1,"kind":"file"}`, name)
		}
		b.WriteString(`]}`)
		w := request(h, "POST", "/api/coverage-records?projectId=1", b.String())
		if w.Code != 201 {
			t.Fatalf("base %q (%d bytes): %d %s", base, b.Len(), w.Code, w.Body.String())
		}
	}
}

// The worst case behind coverageCreateMaxBodyBytes: every name rune is a \u-escaped surrogate pair.
func TestCoverageRecordsAcceptFullyEscapedBreakdown(t *testing.T) {
	h := NewHandler(fresh())
	const escapedEmoji = `\ud83d\ude00`
	const escapedMe = `\u3081`
	var b strings.Builder
	b.WriteString(`{"percent":50,"branch":"main","note":"` + strings.Repeat(escapedMe, maxCoverageNote) + `","packages":[`)
	for i := 0; i < maxCoveragePackageCount; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		prefix := fmt.Sprintf("%03d", i)
		name := prefix + strings.Repeat(escapedEmoji, maxCoveragePackageName-len(prefix))
		b.WriteString(`{"name":"` + name + `","percent":1,"kind":"file"}`)
	}
	b.WriteString(`]}`)
	if b.Len() <= 1<<20 {
		t.Fatalf("worst-case body should exceed 1 MiB, got %d bytes", b.Len())
	}
	w := request(h, "POST", "/api/coverage-records?projectId=1", b.String())
	if w.Code != 201 {
		t.Fatalf("fully escaped body (%d bytes): %d %s", b.Len(), w.Code, w.Body.String())
	}
	var created CoverageRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if len(created.Packages) != maxCoveragePackageCount ||
		created.Packages[0].Name != "000"+strings.Repeat("😀", maxCoveragePackageName-3) {
		t.Fatalf("decoded names: %d %q", len(created.Packages), created.Packages[0].Name)
	}
}

func TestCoverageRecordsBodyLimitBoundary(t *testing.T) {
	h := NewHandler(fresh())
	// Leading whitespace is valid JSON, so only the body size decides the outcome.
	payload := `{"percent":50,"branch":"main"}`
	inside := strings.Repeat(" ", coverageCreateMaxBodyBytes-len(payload)-100) + payload
	w := request(h, "POST", "/api/coverage-records?projectId=1", inside)
	if w.Code != 201 {
		t.Fatalf("body just under the limit: %d %s", w.Code, w.Body.String())
	}
	over := strings.Repeat(" ", coverageCreateMaxBodyBytes) + payload
	w = request(h, "POST", "/api/coverage-records?projectId=1", over)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "有効なJSONが必要です") {
		t.Fatalf("body over the limit: %d %s", w.Code, w.Body.String())
	}
}
