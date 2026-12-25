package aicall

import (
	"fmt"

	"scrumboard/internal/kanban"
)

// VideoNote is the text that tells the model how many videos were attached (a video itself is
// never sent); ok is false when there are none.
func VideoNote(images []kanban.ChatImage) (note string, ok bool) {
	videos := 0
	for _, img := range images {
		if img.IsVideo() {
			videos++
		}
	}
	if videos == 0 {
		return "", false
	}
	return fmt.Sprintf("動画を添付しました（%d本。動画の中身は見えません）。", videos), true
}
