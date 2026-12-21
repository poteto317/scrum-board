package kanban

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// selectsBytesColumn matches a column list that names bytes or takes every column (SELECT * / t.*).
var selectsBytesColumn = regexp.MustCompile(`(?i)\bbytes\b|select\s+\*|[a-z_]\.\*`)

func countBytesSelects(sqls []string) int {
	n := 0
	for _, q := range sqls {
		if strings.Contains(strings.ToLower(q), "project_ai_chat_images") && selectsBytesColumn.MatchString(q) {
			n++
		}
	}
	return n
}

// The recording connector sees the queries (a 200 selects bytes), so the 0 of a 304 means something.
func TestProjectAIChatImage304DoesNotSelectBytesMySQL(t *testing.T) {
	db, rec := recordingMySQLDB(t)
	repo := MySQLRepository{DB: db}
	h := NewHandler(repo)
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)

	rec.Reset()
	ok := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID)
	if ok.Code != 200 || countBytesSelects(rec.Snapshot()) < 1 {
		t.Fatalf("200: %d, bytes selects=%d (the recorder must see the body query): %v", ok.Code, countBytesSelects(rec.Snapshot()), rec.Snapshot())
	}
	etag := ok.Header().Get("ETag")

	rec.Reset()
	nm := getProjectAIChatImageContent(h, 1, id, etag, HandlerTestSessionID)
	if nm.Code != 304 {
		t.Fatalf("304 expected, got %d", nm.Code)
	}
	if got := rec.Snapshot(); countBytesSelects(got) != 0 || !strings.Contains(strings.Join(got, "\n"), "project_ai_chat_images") {
		t.Fatalf("a 304 must read the image row but not bytes: %v", got)
	}

	// The meta read alone never selects the bytes either.
	rec.Reset()
	if _, err := repo.GetProjectAIChatImageMeta(t.Context(), 1, 1, id); err != nil {
		t.Fatal(err)
	}
	if countBytesSelects(rec.Snapshot()) != 0 {
		t.Fatalf("meta selects bytes: %v", rec.Snapshot())
	}
}

// A video's bytes are skipped by the CASE (MySQL does not read the blob of a skipped branch).
func TestListChatImagesSQLSkipsVideoBytes(t *testing.T) {
	src, err := os.ReadFile("ai_project_chat_image_repo.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "CASE WHEN content_type LIKE 'video/%%' THEN NULL ELSE bytes END") {
		t.Fatal("the list query must skip the bytes of a video, not only keep the bytes of images")
	}
}
