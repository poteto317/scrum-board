package kanban

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// countingImageRepo counts which image reads the handler makes. bodyErr, when set, is what the
// body read answers (the row vanished between the meta read and the body read).
type countingImageRepo struct {
	*memoryRepo
	metaCalls, bodyCalls int
	bodyErr              error
}

func (c *countingImageRepo) GetProjectAIChatImageMeta(ctx context.Context, projectID, userID, imageID int64) (ProjectAIChatImageMeta, error) {
	c.metaCalls++
	return c.memoryRepo.GetProjectAIChatImageMeta(ctx, projectID, userID, imageID)
}

func (c *countingImageRepo) GetProjectAIChatImage(ctx context.Context, projectID, userID, imageID int64) (ProjectAIChatImage, []byte, error) {
	c.bodyCalls++
	if c.bodyErr != nil {
		return ProjectAIChatImage{}, nil, c.bodyErr
	}
	return c.memoryRepo.GetProjectAIChatImage(ctx, projectID, userID, imageID)
}

// imageHTTPSetup is what the HTTP checks of the image content need from a backend.
type imageHTTPSetup struct {
	h              http.Handler
	ownerSession   string
	otherSession   string // another user, who owns no image
	otherProjectID int64
}

// checkProjectAIChatImageContentHTTP is the HTTP contract of the content route, run against the
// memory repository and MySQL; the subtests name each rule.
func checkProjectAIChatImageContentHTTP(t *testing.T, s imageHTTPSetup) {
	t.Helper()
	id := uploadProjectAIChatImagePNG(t, s.h, 1, s.ownerSession)
	ok := getProjectAIChatImageContent(s.h, 1, id, "", s.ownerSession)
	etag := ok.Header().Get("ETag")
	t.Run("c: 200 carries the headers and the bytes", func(t *testing.T) {
		if ok.Code != http.StatusOK || etag == "" || ok.Header().Get("Cache-Control") != attachmentCacheControl ||
			ok.Header().Get("Vary") != "Cookie, Authorization" || ok.Header().Get("Content-Type") != "image/png" ||
			!strings.HasPrefix(etag, `"`+strconv.FormatInt(id, 10)+"-") || ok.Body.Len() != len(pngBytes()) {
			t.Fatalf("200: %d headers=%v body=%d", ok.Code, ok.Header(), ok.Body.Len())
		}
	})
	t.Run("b: 304 carries the headers and no body", func(t *testing.T) {
		nm := getProjectAIChatImageContent(s.h, 1, id, etag, s.ownerSession)
		if nm.Code != http.StatusNotModified || nm.Body.Len() != 0 || nm.Header().Get("ETag") != etag ||
			nm.Header().Get("Cache-Control") != attachmentCacheControl || nm.Header().Get("Vary") != "Cookie, Authorization" {
			t.Fatalf("304: %d headers=%v body=%d", nm.Code, nm.Header(), nm.Body.Len())
		}
	})
	// (a) the owner's valid ETag does not open another user's or another project's request.
	for name, get := range map[string]func() *httptest.ResponseRecorder{
		"another user": func() *httptest.ResponseRecorder {
			return getProjectAIChatImageContent(s.h, 1, id, etag, s.otherSession)
		},
		"another project": func() *httptest.ResponseRecorder {
			return getProjectAIChatImageContent(s.h, s.otherProjectID, id, etag, s.ownerSession)
		},
	} {
		t.Run("a: "+name+" gets a 404 without cache headers", func(t *testing.T) {
			rec := get()
			if rec.Code != http.StatusNotFound || rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") == attachmentCacheControl {
				t.Fatalf("%d headers=%v", rec.Code, rec.Header())
			}
		})
	}
	t.Run("range and If-Modified-Since are served by ServeContent with the cache headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/projects/1/ai-chat-images/"+strconv.FormatInt(id, 10)+"/content", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: s.ownerSession})
		req.Header.Set("Range", "bytes=0-3")
		rec := httptest.NewRecorder()
		s.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusPartialContent || rec.Body.Len() != 4 || rec.Header().Get("ETag") != etag ||
			rec.Header().Get("Cache-Control") != attachmentCacheControl {
			t.Fatalf("range: %d headers=%v body=%d", rec.Code, rec.Header(), rec.Body.Len())
		}
		lastModified := ok.Header().Get("Last-Modified")
		if lastModified == "" {
			t.Fatal("200 has no Last-Modified")
		}
		req = httptest.NewRequest(http.MethodGet, "/api/projects/1/ai-chat-images/"+strconv.FormatInt(id, 10)+"/content", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: s.ownerSession})
		req.Header.Set("If-Modified-Since", lastModified)
		rec = httptest.NewRecorder()
		s.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("Cache-Control") != attachmentCacheControl {
			t.Fatalf("If-Modified-Since: %d headers=%v body=%d", rec.Code, rec.Header(), rec.Body.Len())
		}
	})
	t.Run("e: the old <id>-<size> ETag does not revalidate", func(t *testing.T) {
		old := `"` + strconv.FormatInt(id, 10) + "-" + strconv.Itoa(len(pngBytes())) + `"`
		if rec := getProjectAIChatImageContent(s.h, 1, id, old, s.ownerSession); rec.Code != http.StatusOK {
			t.Fatalf("old-form ETag %s: %d want 200", old, rec.Code)
		}
	})
	t.Run("f: anonymous is a 401 without cache headers", func(t *testing.T) {
		if rec := getProjectAIChatImageContent(s.h, 1, id, etag, ""); rec.Code != http.StatusUnauthorized || rec.Header().Get("ETag") != "" {
			t.Fatalf("anonymous: %d headers=%v", rec.Code, rec.Header())
		}
	})
}

func TestProjectAIChatImageContentHTTPMemory(t *testing.T) {
	f := newToolFixture(t)
	checkProjectAIChatImageContentHTTP(t, imageHTTPSetup{
		h: NewHandler(f.repo), ownerSession: HandlerTestSessionID, otherSession: "member-session", otherProjectID: f.other.ID,
	})
}

// The body is not read for a 304 (the point of reading the meta first).
func TestProjectAIChatImage304DoesNotReadTheBody(t *testing.T) {
	repo := &countingImageRepo{memoryRepo: fresh()}
	h := NewHandler(repo)
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)
	etag := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID).Header().Get("ETag")
	repo.metaCalls, repo.bodyCalls = 0, 0
	if rec := getProjectAIChatImageContent(h, 1, id, etag, HandlerTestSessionID); rec.Code != http.StatusNotModified {
		t.Fatalf("304 expected, got %d", rec.Code)
	}
	if repo.metaCalls != 1 || repo.bodyCalls != 0 {
		t.Fatalf("meta=%d body=%d want 1 and 0", repo.metaCalls, repo.bodyCalls)
	}
	// A 200 reads the meta once and the body once.
	repo.metaCalls, repo.bodyCalls = 0, 0
	if rec := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID); rec.Code != http.StatusOK {
		t.Fatalf("200 expected, got %d", rec.Code)
	}
	if repo.metaCalls != 1 || repo.bodyCalls != 1 {
		t.Fatalf("meta=%d body=%d want 1 and 1", repo.metaCalls, repo.bodyCalls)
	}
}

// (d) The row vanishes between the meta read and the body read: a 404 without the cache headers
// (they are set only once the body is in hand).
func TestProjectAIChatImageVanishingBetweenMetaAndBodyIs404WithoutCacheHeaders(t *testing.T) {
	repo := &countingImageRepo{memoryRepo: fresh()}
	h := NewHandler(repo)
	id := uploadProjectAIChatImagePNG(t, h, 1, HandlerTestSessionID)
	repo.bodyErr = ErrNotFound
	rec := getProjectAIChatImageContent(h, 1, id, "", HandlerTestSessionID)
	if rec.Code != http.StatusNotFound || rec.Header().Get("ETag") != "" || rec.Header().Get("Cache-Control") == attachmentCacheControl {
		t.Fatalf("%d headers=%v", rec.Code, rec.Header())
	}
}

func TestProjectAIChatImageContentHTTPMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	repo := MySQLRepository{DB: db}
	_, other := mysqlSecondUserAndProject(t, repo)
	member, err := repo.GetUserByLoginName(t.Context(), "member1")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := repo.CreateSession(t.Context(), member.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	checkProjectAIChatImageContentHTTP(t, imageHTTPSetup{
		h: NewHandler(repo), ownerSession: HandlerTestSessionID, otherSession: sess.ID, otherProjectID: other.ID,
	})
}
