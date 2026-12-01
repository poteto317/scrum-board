package kanban

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"testing"
)

func TestPurgeOrphanAttachmentBlobsBranches(t *testing.T) {
	repo := fresh()
	blobs := NewMemoryBlobStorage()
	put := func(key string) {
		t.Helper()
		body := []byte("x")
		if err := blobs.Put(context.Background(), key, bytes.NewReader(body), int64(len(body)), "image/png"); err != nil {
			t.Fatal(err)
		}
	}
	put("keep-existing")
	put("orphan-key")

	h := handler{repo: repo, blobs: blobs}
	r := httptest.NewRequest("POST", "/api/trash/purge", nil)

	hNil := handler{repo: repo, blobs: nil}
	hNil.purgeOrphanAttachmentBlobs(r, []string{"x"})
	h.purgeOrphanAttachmentBlobs(r, nil)
	h.purgeOrphanAttachmentBlobs(r, []string{})

	repo.attachmentKeyExists = map[string]bool{"keep-existing": true}
	h.purgeOrphanAttachmentBlobs(r, []string{"", "keep-existing", "orphan-key"})
	if _, _, err := blobs.Get(context.Background(), "keep-existing"); err != nil {
		t.Fatalf("existing key should remain: %v", err)
	}
	if _, _, err := blobs.Get(context.Background(), "orphan-key"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan-key should be purged, err=%v", err)
	}

	repo.attachmentKeyExistsFail = errors.New("exists boom")
	put("err-key")
	h.purgeOrphanAttachmentBlobs(r, []string{"err-key"})
	if _, _, err := blobs.Get(context.Background(), "err-key"); err != nil {
		t.Fatalf("exists err should skip delete: %v", err)
	}
}
