package kanban

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The ETag of an image is made from the row (id and created_at), which is valid only while the
// bytes never change after the insert. This pins that premise in the source: the statements on
// project_ai_chat_images must not write bytes, content_type or created_at after the insert.
func TestProjectAIChatImageRowIsFrozenAfterInsert(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	update := regexp.MustCompile("(?is)UPDATE\\s+project_ai_chat_images\\b[^;`]*?\\bSET\\s+(.*?)(?:WHERE|`)")
	// What the ETag is made from (created_at, and the id) and what the response serves from the row
	// (bytes, content_type) must not change after the insert: a 304 would keep the old image.
	frozen := regexp.MustCompile("(?i)\\b(bytes|content_type|created_at)\\b")
	replace := regexp.MustCompile("(?i)REPLACE\\s+INTO\\s+project_ai_chat_images")
	insertUpsert := regexp.MustCompile("(?is)INSERT\\s+INTO\\s+project_ai_chat_images[^`;]*ON\\s+DUPLICATE\\s+KEY\\s+UPDATE")
	updates := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range update.FindAllStringSubmatch(string(src), -1) {
			updates++
			if col := frozen.FindString(m[1]); col != "" {
				t.Fatalf("%s: UPDATE project_ai_chat_images writes %s (%q): the ETag assumes the row's image never changes", f, col, m[1])
			}
		}
		if replace.Match(src) || insertUpsert.Match(src) {
			t.Fatalf("%s: REPLACE / upsert on project_ai_chat_images would rewrite bytes", f)
		}
	}
	if updates == 0 {
		t.Fatal("no UPDATE project_ai_chat_images found: the pattern no longer matches the source")
	}
}
