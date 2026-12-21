package kanban

import (
	"strings"
	"testing"
)

// A MEDIUMBLOB column from before videos becomes LONGBLOB at start (and a second start leaves
// it), and a video larger than MEDIUMBLOB holds (about 16 MiB) is stored whole.
func TestProjectAIChatImageBytesBecomesLongblobMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := t.Context()
	mustExec(t, db, `ALTER TABLE project_ai_chat_images MODIFY bytes MEDIUMBLOB NOT NULL`)
	for i := 0; i < 2; i++ {
		if err := r.InitializeProjectAIChat(ctx); err != nil {
			t.Fatal(err)
		}
		var dataType string
		if err := db.QueryRow(`SELECT DATA_TYPE FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'project_ai_chat_images' AND COLUMN_NAME = 'bytes'`).Scan(&dataType); err != nil {
			t.Fatal(err)
		}
		if !strings.EqualFold(dataType, "longblob") {
			t.Fatalf("start %d: bytes is %s", i+1, dataType)
		}
	}
	data := mp4Bytes(20 << 20)
	img, err := r.CreateProjectAIChatImage(ctx, 1, 1, "video/mp4", data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM project_ai_chat_images WHERE id=?`, img.ID) })
	_, got, err := r.GetProjectAIChatImage(ctx, 1, 1, img.ID)
	if err != nil || len(got) != len(data) {
		t.Fatalf("stored %d of %d bytes: %v", len(got), len(data), err)
	}
	// Past images of a message: a video's bytes are not selected.
	if _, err := r.ListProjectAIChatImagesByMessageIDs(ctx, 1, 1, []int64{1}); err != nil {
		t.Fatal(err)
	}
}
