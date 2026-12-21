package kanban

import (
	"errors"
	"sync"
	"testing"
)

func TestCheckPendingLimits(t *testing.T) {
	const max = projectAIChatImagePendingMaxBytes
	cases := []struct {
		name                string
		count, bytes, extra int64
		want                error
	}{
		{"empty", 0, 0, 1, nil},
		{"one below the count", projectAIChatImagePendingMax - 1, 0, 1, nil},
		{"count full", projectAIChatImagePendingMax, 0, 1, errProjectAIChatImagePendingFull},
		{"count over", projectAIChatImagePendingMax + 3, 0, 1, errProjectAIChatImagePendingFull},
		{"bytes exactly at the cap", 1, max - 10, 10, nil},
		{"bytes one over", 1, max - 10, 11, errProjectAIChatImagePendingBytes},
		{"count wins over bytes", projectAIChatImagePendingMax, max, 1, errProjectAIChatImagePendingFull},
	}
	for _, c := range cases {
		if got := checkPendingLimits(c.count, c.bytes, c.extra); !errors.Is(got, c.want) || (c.want == nil && got != nil) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Uploads of one user×project that run at once cannot pass the byte cap together.
func TestCreateProjectAIChatImageConcurrentUploadsStayWithinCapMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := t.Context()
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM project_ai_chat_images WHERE project_id=1 AND user_id=1`) })
	_, _ = db.Exec(`DELETE FROM project_ai_chat_images WHERE project_id=1 AND user_id=1`)
	const uploads = 6 // 6 x 25 MiB against a 100 MiB cap
	data := mp4Bytes(25 << 20)
	errs := make([]error, uploads)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = r.CreateProjectAIChatImage(ctx, 1, 1, "video/mp4", data)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, errProjectAIChatImagePendingBytes), errors.Is(err, errProjectAIChatImageBusy):
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	var stored int64
	if err := db.QueryRow(`SELECT COALESCE(SUM(OCTET_LENGTH(bytes)),0) FROM project_ai_chat_images
WHERE project_id=1 AND user_id=1 AND message_id IS NULL`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored > projectAIChatImagePendingMaxBytes || stored != int64(ok)*int64(len(data)) || ok < 1 || ok > 4 {
		t.Fatalf("stored %d bytes after %d successes (cap %d)", stored, ok, int64(projectAIChatImagePendingMaxBytes))
	}
	// The named lock is released: a new upload is not "busy" (it fails only on the cap).
	_, err := r.CreateProjectAIChatImage(ctx, 1, 1, "video/mp4", data)
	if errors.Is(err, errProjectAIChatImageBusy) {
		t.Fatalf("lock still held: %v", err)
	}
}
