package kanban

import "testing"

// Every type the chat can attach has its own extension; the others get ".bin".
func TestAttachmentExtensionForMIME(t *testing.T) {
	want := map[string]string{
		"image/png":       ".png",
		"image/jpeg":      ".jpg",
		"image/gif":       ".gif",
		"image/webp":      ".webp",
		"video/mp4":       ".mp4",
		"video/webm":      ".webm",
		"video/quicktime": ".mov",
	}
	for mime := range allowedAttachmentMIME {
		if mime == "application/pdf" {
			continue // a PDF cannot be attached to the chat
		}
		if got, ok := want[mime]; !ok || attachmentExtensionForMIME(mime) != got {
			t.Errorf("%s: %q", mime, attachmentExtensionForMIME(mime))
		}
	}
	for mime, ext := range want {
		if !isChatAttachableMIME(mime) || attachmentExtensionForMIME(mime) != ext {
			t.Errorf("%s: %q, want %q", mime, attachmentExtensionForMIME(mime), ext)
		}
	}
	for _, mime := range []string{"", "application/pdf", "video/x-matroska", "IMAGE/PNG"} {
		if got := attachmentExtensionForMIME(mime); got != ".bin" {
			t.Errorf("%q: %q", mime, got)
		}
	}
}
