package kanban

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFitsUserAttachments(t *testing.T) {
	for _, c := range []struct {
		used, add int64
		want      error
	}{
		{0, maxAttachmentBytesPerUser, nil},
		{maxAttachmentBytesPerUser - 10, 10, nil},
		{maxAttachmentBytesPerUser - 10, 11, ErrAttachmentUserQuota},
		{maxAttachmentBytesPerUser + 5, 1, ErrAttachmentUserQuota},
	} {
		if err := fitsUserAttachments(c.used, c.add); err != c.want {
			t.Errorf("%d + %d: %v", c.used, c.add, err)
		}
	}
}

func TestUserAttachmentQuota(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		target, own := w.project(t, w.alice, "target"), w.project(t, w.alice, "own", w.bob)
		left, ofAdmin := w.project(t, w.bob, "left", w.alice), w.project(t, w.admin, "of admin", w.alice)
		if err := w.r.RemoveProjectMember(t.Context(), left, w.alice.ID); err != nil {
			t.Fatal(err)
		}
		targetItem := w.item(t, target)
		trashed := w.item(t, own)
		if err := w.r.DeleteItem(t.Context(), trashed.ID); err != nil {
			t.Fatal(err)
		}
		attachment := func(itemID int64, u User) func(int64) {
			return func(size int64) { w.addAttachment(itemID, u.ID, size) }
		}
		image := func(projectID int64, u User, sent bool) func(int64) {
			return func(size int64) { w.addImage(projectID, u.ID, size, time.Hour, sent) }
		}
		for _, c := range []struct {
			name    string
			add     func(size int64)
			counted bool
		}{
			{"attachment", attachment(w.item(t, own).ID, w.alice), true},
			{"attachment in the trash", attachment(trashed.ID, w.alice), true},
			{"attachment of someone else", attachment(w.item(t, own).ID, w.bob), false},
			{"attachment in a project the user left", attachment(w.item(t, left).ID, w.alice), false},
			{"attachment in the project of an admin", attachment(w.item(t, ofAdmin).ID, w.alice), false},
			{"sent image", image(own, w.alice, true), true},
			{"unsent image", image(own, w.alice, false), true},
			{"image of someone else", image(own, w.bob, true), false},
			{"image in a project the user left", image(left, w.alice, true), false},
			{"image in the project of an admin", image(ofAdmin, w.alice, true), false},
		} {
			for how, upload := range map[string]func() error{
				"attach":     func() error { return w.attach(w.alice, targetItem.ID) },
				"send image": func() error { return w.sendImage(w.alice, target) },
			} {
				left := maxAttachmentBytesPerUser - int64(len(pngBytes()))
				w.clearFiles()
				c.add(left)
				if err := upload(); err != nil {
					t.Errorf("%s, %s up to the limit: %v", c.name, how, err)
				}
				w.clearFiles()
				c.add(left + 1)
				if err := upload(); errors.Is(err, ErrAttachmentUserQuota) != c.counted || (!c.counted && err != nil) {
					t.Errorf("%s, %s one byte over: %v", c.name, how, err)
				}
			}
		}
	})
}

func TestUserAttachmentQuotaDoesNotHoldForAdmins(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		ofAlice, other, ofAdmin := w.project(t, w.alice, "of alice", w.admin), w.project(t, w.alice, "other", w.admin), w.project(t, w.admin, "of admin", w.alice)
		aliceItem, adminItem, otherItem := w.item(t, ofAlice), w.item(t, ofAdmin), w.item(t, other)
		for _, u := range []User{w.alice, w.admin} {
			w.addAttachment(otherItem.ID, u.ID, maxAttachmentBytesPerUser)
		}
		for name, err := range map[string]error{
			"admin attaches in the project of a member":  w.attach(w.admin, aliceItem.ID),
			"admin sends in the project of a member":     w.sendImage(w.admin, ofAlice),
			"member attaches in the project of an admin": w.attach(w.alice, adminItem.ID),
			"member sends in the project of an admin":    w.sendImage(w.alice, ofAdmin),
		} {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if err := w.attach(w.alice, aliceItem.ID); !errors.Is(err, ErrAttachmentUserQuota) {
			t.Errorf("member in an own project: %v", err)
		}
	})
}

func TestUploadDropsTheExpiredUnsentImagesOfTheUser(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		target, own := w.project(t, w.alice, "target"), w.project(t, w.alice, "own", w.bob)
		item := w.item(t, target)
		const size = maxAttachmentBytesPerUser / 4
		for how, upload := range map[string]func() error{
			"attach":     func() error { return w.attach(w.alice, item.ID) },
			"send image": func() error { return w.sendImage(w.alice, target) },
		} {
			w.clearFiles()
			gone := []int64{
				w.addImage(own, w.alice.ID, 3*size, 25*time.Hour, false),
				w.addImage(target, w.alice.ID, 3*size, 25*time.Hour, false),
			}
			stay := []int64{
				w.addImage(own, w.alice.ID, size, 25*time.Hour, true),
				w.addImage(own, w.alice.ID, size, 23*time.Hour, false),
				w.addImage(own, w.bob.ID, size, 25*time.Hour, false),
			}
			if err := upload(); err != nil {
				t.Errorf("%s: %v", how, err)
			}
			left := w.images()
			for _, id := range gone {
				if slices.Contains(left, id) {
					t.Errorf("%s: expired image %d is still there", how, id)
				}
			}
			for i, id := range stay {
				if !slices.Contains(left, id) {
					t.Errorf("%s: image %d of those that stay is gone", how, i)
				}
			}
		}
	})
}

// The Todo of a chat left open for a day copies its images one by one.
func TestAttachKeepsExpiredImagesWhileThereIsRoom(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		project := w.project(t, w.alice, "p")
		item := w.item(t, project)
		id := w.addImage(project, w.alice.ID, 1, 25*time.Hour, false)
		if err := w.attach(w.alice, item.ID); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(w.images(), id) {
			t.Error("the next image to copy is gone")
		}
	})
}

func TestMakingRoomKeepsTheImagesToCopy(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		project := w.project(t, w.alice, "p")
		item := w.item(t, project)
		size := int64(len(pngBytes()))
		w.addImage(project, w.alice.ID, maxAttachmentBytesPerUser-size-1, time.Hour, true)
		w.addImage(project, w.alice.ID, size, 25*time.Hour, false)
		next := w.addImage(project, w.alice.ID, 1, 25*time.Hour, false)
		if err := w.attachWith(withChatImagesToCopy(t.Context(), []int64{next}), NewMemoryBlobStorage(), w.alice, item.ID); err != nil {
			t.Fatal(err)
		}
		if ids := w.images(); len(ids) != 2 || !slices.Contains(ids, next) {
			t.Errorf("left: %v, want the sent one and %d", ids, next)
		}
	})
}

// cancellingBlobs is a storage whose upload ends because the request was cancelled.
type cancellingBlobs struct {
	BlobStorage
	cancel context.CancelFunc
}

func (b cancellingBlobs) Put(ctx context.Context, _ string, _ io.Reader, _ int64, _ string) error {
	b.cancel()
	return ctx.Err()
}

func TestCancelledAttachmentLeavesNoRowMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	item := w.item(t, w.project(t, w.alice, "p"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := w.attachWith(ctx, cancellingBlobs{cancel: cancel}, w.alice, item.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	var rows int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM item_attachments`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d rows, %v", rows, err)
	}
}

func TestUserAttachmentQuotaCountsAgainAfterComingBack(t *testing.T) {
	eachLimitsWorld(t, func(t *testing.T, w limitsWorld) {
		target, ofBob := w.project(t, w.alice, "target"), w.project(t, w.bob, "of bob", w.alice)
		item := w.item(t, target)
		w.addAttachment(w.item(t, ofBob).ID, w.alice.ID, maxAttachmentBytesPerUser)
		if err := w.r.RemoveProjectMember(t.Context(), ofBob, w.alice.ID); err != nil {
			t.Fatal(err)
		}
		if err := w.attach(w.alice, item.ID); err != nil {
			t.Errorf("after leaving: %v", err)
		}
		if _, err := w.r.AddProjectMember(t.Context(), ofBob, w.alice.ID); err != nil {
			t.Fatal(err)
		}
		if err := w.attach(w.alice, item.ID); !errors.Is(err, ErrAttachmentUserQuota) {
			t.Errorf("after coming back: %v", err)
		}
		comment, err := w.r.CreateComment(t.Context(), item.ID, "c", "alice", w.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = w.r.CreateAttachment(asUser(t.Context(), w.alice), NewMemoryBlobStorage(), item.ID, "comment", &comment.ID, "a.png", "image/png",
			int64(len(pngBytes())), bytes.NewReader(pngBytes()), &w.alice.ID)
		if !errors.Is(err, ErrAttachmentUserQuota) {
			t.Errorf("on a comment: %v", err)
		}
	})
}

func TestUserAttachmentQuotaConcurrentMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	a, b, full := w.project(t, w.alice, "a"), w.project(t, w.alice, "b"), w.project(t, w.alice, "full")
	w.addAttachment(w.item(t, full).ID, w.alice.ID, maxAttachmentBytesPerUser-2*int64(len(pngBytes())))
	uploads := []func() error{
		func() error { return w.sendImage(w.alice, a) },
		func() error { return w.sendImage(w.alice, b) },
	}
	for _, project := range []int64{a, b, a, b} {
		item := w.item(t, project)
		uploads = append(uploads, func() error { return w.attach(w.alice, item.ID) })
	}
	errs := make([]error, len(uploads))
	var wg sync.WaitGroup
	for i, upload := range uploads {
		wg.Go(func() { errs[i] = upload() })
	}
	wg.Wait()
	stored := 0
	for _, err := range errs {
		if err == nil {
			stored++
		} else if !errors.Is(err, ErrAttachmentUserQuota) {
			t.Error(err)
		}
	}
	if stored != 2 {
		t.Fatalf("stored %d, want 2", stored)
	}
}

// First uploads of different people do not wait for each other in a circle.
func TestFirstImagesOfDifferentUsersMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	project := w.project(t, w.alice, "p", w.bob, w.admin)
	for range 5 {
		w.clearFiles()
		var wg sync.WaitGroup
		for _, u := range []User{w.alice, w.bob, w.admin} {
			w.addImage(project, u.ID, 1, 25*time.Hour, false)
			wg.Go(func() {
				if err := w.sendImage(u, project); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	}
}

func TestCreateAttachmentReportsABusyLockOfTheUser(t *testing.T) {
	db := sql.OpenDB(&lockFakeConnector{busy: true})
	defer db.Close()
	err := limitsWorld{r: MySQLRepository{DB: db}}.attach(User{ID: 1}, 1)
	if !errors.Is(err, errUserAttachmentsBusy) {
		t.Fatalf("err = %v", err)
	}
}

func TestChatImageSizesMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	target, own := w.project(t, w.alice, "target"), w.project(t, w.alice, "own")
	sizeOf := func(id int64) (size int64) {
		t.Helper()
		if err := w.db.QueryRow(`SELECT byte_size FROM project_ai_chat_images WHERE id = ?`, id).Scan(&size); err != nil {
			t.Fatal(err)
		}
		return size
	}
	// A server from before the column writes 0. The upload counts such a row at its real size.
	item := w.item(t, own)
	const old = 1000
	for over, want := range []error{nil, ErrAttachmentUserQuota} {
		w.clearFiles()
		w.addAttachment(item.ID, w.alice.ID, maxAttachmentBytesPerUser-old-int64(len(pngBytes()))+int64(over))
		id := w.addImage(own, w.alice.ID, 0, time.Hour, true)
		mustExec(t, w.db, `UPDATE project_ai_chat_images SET bytes = REPEAT('x', 1000)`)
		if want != nil {
			if err := w.attach(w.alice, item.ID); !errors.Is(err, want) {
				t.Fatalf("attach, %d over: %v", over, err)
			}
			mustExec(t, w.db, `UPDATE project_ai_chat_images SET byte_size = 0`)
		}
		if err := w.sendImage(w.alice, target); !errors.Is(err, want) {
			t.Fatalf("%d over: %v", over, err)
		}
		if want != nil {
			continue
		}
		if got := sizeOf(id); got != old {
			t.Errorf("old row: %d", got)
		}
		if got := sizeOf(slices.Max(w.images())); got != int64(len(pngBytes())) {
			t.Errorf("new row: %d", got)
		}
	}
}

func TestStorageLimitMigrationsMySQL(t *testing.T) {
	w := mysqlLimitsWorld(t)
	r := w.r.(MySQLRepository)
	project := w.project(t, w.alice, "p")
	id := w.addImage(project, w.alice.ID, 1, time.Hour, true)
	mustExec(t, w.db, `UPDATE project_ai_chat_images SET bytes = REPEAT('x', 1234)`)
	mustExec(t, w.db, `ALTER TABLE project_ai_chat_images DROP COLUMN byte_size`)
	mustExec(t, w.db, `ALTER TABLE item_attachments DROP INDEX attachments_created_by`)
	for range 2 {
		if err := r.InitializeProjectAIChat(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := r.InitializeItemAttachments(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	var size int64
	if err := w.db.QueryRow(`SELECT byte_size FROM project_ai_chat_images WHERE id = ?`, id).Scan(&size); err != nil || size != 1234 {
		t.Errorf("size %d, %v", size, err)
	}
	if has, err := r.indexExists(t.Context(), "item_attachments", "attachments_created_by"); err != nil || !has {
		t.Errorf("index: %v, %v", has, err)
	}
}

// fullUserHandler is a member who has nothing left, with an item in an own project.
func fullUserHandler(t *testing.T) (http.Handler, *memoryRepo, Item) {
	m := fresh()
	m.users[0].Role = RoleMember
	m.projects[0].CreatedByUserID = &m.users[0].ID
	m.projects = append(m.projects, Project{ID: 2, Name: "two", CreatedByUserID: &m.users[0].ID})
	m.ensureProjectAIChatImages()
	project := int64(1)
	item, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, ProjectID: &project, Title: "t"})
	if err != nil {
		t.Fatal(err)
	}
	message := int64(1)
	m.nextProjectAIChatImageID = 2
	m.projectAIChatImages[1] = memoryProjectAIChatImage{meta: ProjectAIChatImage{ID: 1, ProjectID: 2, UserID: m.users[0].ID, MessageID: &message, ByteSize: maxAttachmentBytesPerUser, CreatedAt: time.Now()}}
	m.projectAIChatImages[2] = memoryProjectAIChatImage{meta: ProjectAIChatImage{ID: 2, ProjectID: 1, UserID: m.users[0].ID, ContentType: "image/png", ByteSize: 1, CreatedAt: time.Now()}, data: pngBytes()}
	return NewHandler(m, WithBlobStorage(NewMemoryBlobStorage())), m, item
}

func TestUserAttachmentQuotaAnswers(t *testing.T) {
	h, _, item := fullUserHandler(t)
	number := strconv.FormatInt(item.Number, 10)
	for _, path := range []string{"/api/projects/1/ai-chat-images", "/api/items/by-number/" + number + "/attachments?projectId=1"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, multipartImageRequest(t, "POST", path, "a.png", "image/png", pngBytes(), HandlerTestSessionID))
		if w.Code != 400 || !strings.Contains(w.Body.String(), msgAttachmentUserQuota) {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	w := request(h, "POST", "/api/items/by-number/"+number+"/attachments/from-ai-chat-images?projectId=1", `{"imageIds":[2]}`)
	var got struct {
		Attached, Failed int
		Message          string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 || got.Attached != 0 || got.Failed != 1 || got.Message != msgAttachmentUserQuota {
		t.Errorf("copy: %d %s", w.Code, w.Body)
	}
}

func TestCopyingExpiredImagesAtTheQuota(t *testing.T) {
	h, m, item := fullUserHandler(t)
	size := int64(len(pngBytes()))
	sent := m.projectAIChatImages[1]
	sent.meta.ByteSize = maxAttachmentBytesPerUser - 2*size
	m.projectAIChatImages[1] = sent
	for _, id := range []int64{2, 3} {
		m.projectAIChatImages[id] = memoryProjectAIChatImage{data: pngBytes(), meta: ProjectAIChatImage{ID: id, ProjectID: 1, UserID: m.users[0].ID,
			ContentType: "image/png", ByteSize: size, CreatedAt: time.Now().Add(-25 * time.Hour)}}
	}
	path := "/api/items/by-number/" + strconv.FormatInt(item.Number, 10) + "/attachments/from-ai-chat-images?projectId=1"
	w := request(h, "POST", path, `{"imageIds":[2,3]}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"attached":2`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestAttachmentRefusalIsOnlyForRules(t *testing.T) {
	for _, err := range []error{ErrNotFound, errors.New("disk")} {
		if status, message := attachmentRefusal(err); status != 0 || message != "" {
			t.Errorf("%v: %d %q", err, status, message)
		}
	}
	if status, message := attachmentRefusal(errUserAttachmentsBusy); status != 503 || message != attachmentSlotBusyMsg {
		t.Errorf("busy: %d %q", status, message)
	}
}
