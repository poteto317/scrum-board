package kanban

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// openOverrideRepo replaces OpenAttachmentContent of the in-memory repository.
type openOverrideRepo struct {
	*memoryRepo
	open func(ctx context.Context, blobs BlobStorage, itemID, id int64) (io.ReadCloser, string, error)
}

func (o *openOverrideRepo) OpenAttachmentContent(ctx context.Context, blobs BlobStorage, itemID, id int64) (io.ReadCloser, string, error) {
	return o.open(ctx, blobs, itemID, id)
}

type readCounter struct {
	r io.Reader
	n int
}

func (c *readCounter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func (c *readCounter) Close() error { return nil }

func TestLoadVideoAttachmentContentChecksByteSize(t *testing.T) {
	load := func(stream, byteSize int) ([]byte, string, error, *readCounter) {
		src := &readCounter{r: bytes.NewReader(make([]byte, stream))}
		repo := &openOverrideRepo{open: func(context.Context, BlobStorage, int64, int64) (io.ReadCloser, string, error) {
			return src, "video/webm", nil
		}}
		data, ct, err := handler{repo: repo}.loadVideoAttachmentContent(t.Context(), 1, 2, "video/mp4", int64(byteSize))
		return data, ct, err, src
	}
	data, ct, err, _ := load(100, 100)
	if err != nil || len(data) != 100 || ct != "video/webm" {
		t.Fatalf("ok: %d %q %v", len(data), ct, err)
	}
	if _, _, err, _ = load(99, 100); err == nil {
		t.Fatal("short blob must fail")
	}
	// A blob longer than ByteSize is cut one byte past it, never read in full.
	_, _, err, src := load(10000, 100)
	if err == nil {
		t.Fatal("long blob must fail")
	}
	if src.n > 101 {
		t.Fatalf("read %d bytes, want at most 101", src.n)
	}
	if _, _, err, _ = load(0, 0); err != nil {
		t.Fatalf("empty: %v", err)
	}
	openErr := errors.New("boom")
	repo := &openOverrideRepo{open: func(context.Context, BlobStorage, int64, int64) (io.ReadCloser, string, error) {
		return nil, "", openErr
	}}
	if _, _, err = (handler{repo: repo}).loadVideoAttachmentContent(t.Context(), 1, 2, "video/mp4", 1); !errors.Is(err, openErr) {
		t.Fatalf("open error: %v", err)
	}
}

func videoHoldFixture(t *testing.T, limit int, open func(ctx context.Context, blobs BlobStorage, itemID, id int64) (io.ReadCloser, string, error)) (http.Handler, string) {
	t.Helper()
	mem := fresh()
	repo := &openOverrideRepo{memoryRepo: mem}
	blobs := NewMemoryBlobStorage()
	h := NewHandler(repo, WithBlobStorage(blobs), withVideoHoldLimit(limit))
	card := newVideoCard(t, mem, "v")
	rec := uploadVideo(t, h, card.Number, "video/mp4", mp4Bytes(4096))
	var att Attachment
	if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	repo.open = func(ctx context.Context, b BlobStorage, itemID, id int64) (io.ReadCloser, string, error) {
		if open != nil {
			return open(ctx, b, itemID, id)
		}
		return mem.OpenAttachmentContent(ctx, b, itemID, id)
	}
	return h, "/api/items/by-number/" + strconv.FormatInt(card.Number, 10) + "/attachments/" + strconv.FormatInt(att.ID, 10) + "/content"
}

func TestGetAttachmentContentVideoErrorResponses(t *testing.T) {
	h, path := videoHoldFixture(t, 2, func(context.Context, BlobStorage, int64, int64) (io.ReadCloser, string, error) {
		return io.NopCloser(strings.NewReader("short")), "video/mp4", nil
	})
	if rec := request(h, "GET", path, ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("byte size mismatch: %d %s", rec.Code, rec.Body)
	}
	h, path = videoHoldFixture(t, 2, func(context.Context, BlobStorage, int64, int64) (io.ReadCloser, string, error) {
		return nil, "", ErrNotFound
	})
	if rec := request(h, "GET", path, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("not found: %d %s", rec.Code, rec.Body)
	}
	// The hold is given back after an error: the next GET may take it (limit 1).
	h, path = videoHoldFixture(t, 1, nil)
	for i := 0; i < 3; i++ {
		if rec := request(h, "GET", path, ""); rec.Code != http.StatusOK {
			t.Fatalf("get %d: %d", i, rec.Code)
		}
	}
}

func TestGetAttachmentContentVideoHoldLimit(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	h2, path2 := videoHoldFixture(t, 1, func(ctx context.Context, b BlobStorage, itemID, id int64) (io.ReadCloser, string, error) {
		close(entered)
		<-release
		return io.NopCloser(bytes.NewReader(mp4Bytes(4096))), "video/mp4", nil
	})
	done := make(chan int, 1)
	go func() { done <- request(h2, "GET", path2, "").Code }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first GET never reached the blob")
	}
	busy := request(h2, "GET", path2, "")
	if busy.Code != http.StatusServiceUnavailable || !strings.Contains(busy.Body.String(), "混雑") {
		t.Fatalf("second GET: %d %s", busy.Code, busy.Body)
	}
	close(release)
	if code := <-done; code != http.StatusOK {
		t.Fatalf("first GET: %d", code)
	}
}

func TestVideoHoldDefaultIsEight(t *testing.T) {
	if maxHeldVideos != 8 {
		t.Fatalf("maxHeldVideos = %d", maxHeldVideos)
	}
}

// maxHeldVideos videos can be held at once (read, stuck in the write: the attachment slots are
// already given back); the next GET is the busy 503, and a place that is given back is usable again.
func TestAttachmentVideoContentHoldLimitBeyondEight(t *testing.T) {
	h, path := videoHoldFixture(t, 0, nil)
	release := make(chan struct{})
	var wg sync.WaitGroup
	writers := make([]*blockingWriter, maxHeldVideos)
	for i := range writers {
		bw := &blockingWriter{ResponseRecorder: httptest.NewRecorder(), writing: make(chan struct{}), release: release}
		writers[i] = bw
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		wg.Add(1)
		go func() { defer wg.Done(); h.ServeHTTP(bw, req) }()
	}
	for i, bw := range writers {
		select {
		case <-bw.writing:
		case <-time.After(5 * time.Second):
			t.Fatalf("GET %d never reached the write", i)
		}
	}
	if busy := request(h, "GET", path, ""); busy.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET beyond the limit: %d", busy.Code)
	}
	close(release)
	wg.Wait()
	for i, bw := range writers {
		if bw.Code != http.StatusOK {
			t.Fatalf("held GET %d: %d", i, bw.Code)
		}
	}
	if ok := request(h, "GET", path, ""); ok.Code != http.StatusOK {
		t.Fatalf("after release: %d", ok.Code)
	}
}
