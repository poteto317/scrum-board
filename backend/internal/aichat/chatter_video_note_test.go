package aichat

import (
	"testing"

	"scrumboard/internal/kanban"
)

func TestVideoNoteBlock(t *testing.T) {
	if _, ok := videoNoteBlock([]kanban.ChatImage{{MediaType: "image/png"}}); ok {
		t.Fatal("no video must give no note")
	}
	b, ok := videoNoteBlock([]kanban.ChatImage{{MediaType: "video/mp4"}, {MediaType: "image/png"}, {MediaType: "video/webm"}})
	if !ok || b.OfText == nil || b.OfText.Text != "動画を添付しました（2本。動画の中身は見えません）。" {
		t.Fatalf("got %+v ok=%v", b, ok)
	}
}
