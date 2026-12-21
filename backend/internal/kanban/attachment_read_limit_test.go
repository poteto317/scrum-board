package kanban

import (
	"errors"
	"io"
	"testing"
)

// countingReader serves n zero bytes (after an optional prefix) and counts what was read.
type countingReader struct {
	prefix []byte
	size   int
	read   int
}

func (c *countingReader) Read(p []byte) (int, error) {
	if c.read >= c.size {
		return 0, io.EOF
	}
	n := len(p)
	if rem := c.size - c.read; n > rem {
		n = rem
	}
	for i := 0; i < n; i++ {
		pos := c.read + i
		if pos < len(c.prefix) {
			p[i] = c.prefix[pos]
		} else {
			p[i] = 0
		}
	}
	c.read += n
	return n, nil
}

func TestReadAttachmentUploadStopsReadingAtLimitOfDeclaredKind(t *testing.T) {
	cases := []struct {
		name   string
		ct     string
		prefix []byte
		limit  int
		want   error
	}{
		{"png", "image/png", pngBytes(), attachmentMaxBytes, errAttachmentImageTooLarge},
		{"pdf", "application/pdf", pdfBytes(), attachmentMaxBytes, errAttachmentImageTooLarge},
		{"mp4", "video/mp4", mp4Bytes(64), attachmentVideoMaxBytes, errAttachmentVideoTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := &countingReader{prefix: c.prefix, size: attachmentVideoMaxBytes + 1<<20}
			_, err := readAttachmentUpload(c.ct, body)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if body.read > c.limit+1 {
				t.Fatalf("read %d bytes, want at most %d", body.read, c.limit+1)
			}
		})
	}
}
