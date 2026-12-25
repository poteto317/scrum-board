package kanban

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"
)

// limitsWorld is a repository with three people, for the tests of the limits that both the MySQL repository
// and the in-memory one must pass. The functions store rows without the checks.
type limitsWorld struct {
	r                 Repository
	db                *sql.DB // nil for the in-memory one
	alice, bob, admin User
	addItems          func(projectID int64, n int)
	archive           func(itemID int64)
	addAttachment     func(itemID, userID, size int64)
	addImage          func(projectID, userID, size int64, age time.Duration, sent bool) int64
	images            func() []int64
	clearFiles        func()
}

func eachLimitsWorld(t *testing.T, check func(*testing.T, limitsWorld)) {
	t.Run("memory", func(t *testing.T) { check(t, memoryLimitsWorld(t)) })
	t.Run("MySQL", func(t *testing.T) { check(t, mysqlLimitsWorld(t)) })
}

func memoryLimitsWorld(t *testing.T) limitsWorld {
	m := fresh()
	m.members = map[int64][]int64{}
	m.ensureAttachments()
	m.ensureProjectAIChatImages()
	user := func(name, role string) User {
		u, err := m.CreateUser(t.Context(), UserCreateInput{LoginName: name, DisplayName: name, Password: "correct horse", Role: role})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	return limitsWorld{
		r: m, alice: user("alice", RoleMember), bob: user("bob", RoleMember), admin: user("carol", RoleAdmin),
		addItems: func(projectID int64, n int) {
			for range n {
				m.cards[m.next] = Item{ID: m.next, Number: m.next, ProjectID: projectID}
				m.next++
			}
		},
		archive: func(itemID int64) {
			c, now := m.cards[itemID], time.Now()
			c.ArchivedAt = &now
			m.cards[itemID] = c
		},
		addAttachment: func(itemID, userID, size int64) {
			id := m.nextAttachmentID
			m.nextAttachmentID++
			m.attachments[id] = memoryAttachment{Attachment: Attachment{ID: id, ItemID: itemID, ByteSize: size}, userID: &userID}
		},
		addImage: func(projectID, userID, size int64, age time.Duration, sent bool) int64 {
			m.nextProjectAIChatImageID++
			id := m.nextProjectAIChatImageID
			meta := ProjectAIChatImage{ID: id, ProjectID: projectID, UserID: userID, ByteSize: size, CreatedAt: time.Now().Add(-age)}
			if sent {
				message := int64(1)
				meta.MessageID = &message
			}
			m.projectAIChatImages[id] = memoryProjectAIChatImage{meta: meta, data: []byte("x")}
			return id
		},
		images: func() (ids []int64) {
			for id := range m.projectAIChatImages {
				ids = append(ids, id)
			}
			return ids
		},
		clearFiles: func() {
			clear(m.attachments)
			clear(m.projectAIChatImages)
		},
	}
}

func mysqlLimitsWorld(t *testing.T) limitsWorld {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	insert := func(query string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(query, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	files := 0
	return limitsWorld{
		r: r, db: db,
		alice: apiKeyTestUser(t, r, "alice", RoleMember), bob: apiKeyTestUser(t, r, "bob", RoleMember), admin: apiKeyTestUser(t, r, "carol", RoleAdmin),
		addItems: func(projectID int64, n int) {
			insert(`INSERT INTO items (column_id, project_id, title, description)
WITH RECURSIVE seq (n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < ?)
SELECT /*+ SET_VAR(cte_max_recursion_depth = 3000) */ (SELECT MIN(id) FROM board_columns WHERE project_id = ?), ?, 'filler', '' FROM seq`, n, projectID, projectID)
		},
		archive: func(itemID int64) { mustExec(t, db, `UPDATE items SET archived_at = NOW(6) WHERE id = ?`, itemID) },
		addAttachment: func(itemID, userID, size int64) {
			files++
			insert(`INSERT INTO item_attachments (item_id, field, object_key, content_type, byte_size, original_name, created_by_user_id)
VALUES (?, 'description', ?, 'image/png', ?, 'a.png', ?)`, itemID, fmt.Sprintf("filler/%d", files), size, userID)
		},
		addImage: func(projectID, userID, size int64, age time.Duration, sent bool) int64 {
			var message any
			if sent {
				message = insert(`INSERT INTO project_ai_messages (project_id, user_id, role, body) VALUES (?, ?, 'user', '')`, projectID, userID)
			}
			return insert(`INSERT INTO project_ai_chat_images (project_id, user_id, content_type, bytes, byte_size, message_id, created_at)
VALUES (?, ?, 'image/png', 'x', ?, ?, ?)`, projectID, userID, size, message, time.Now().UTC().Add(-age))
		},
		images: func() []int64 {
			ids, err := queryIDs(t.Context(), db, `SELECT id FROM project_ai_chat_images`)
			if err != nil {
				t.Fatal(err)
			}
			return ids
		},
		clearFiles: func() {
			mustExec(t, db, `DELETE FROM item_attachments`)
			mustExec(t, db, `DELETE FROM project_ai_chat_images`)
		},
	}
}

func (w limitsWorld) project(t *testing.T, creator User, name string, members ...User) int64 {
	t.Helper()
	p, err := w.r.CreateProject(asUser(t.Context(), creator), name)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range members {
		if _, err := w.r.AddProjectMember(t.Context(), p.ID, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	return p.ID
}

func (w limitsWorld) column(t *testing.T, projectID int64) int64 {
	t.Helper()
	meta, err := w.r.BoardMetaForProject(t.Context(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	return meta.Columns[0].ID
}

func (w limitsWorld) createItem(t *testing.T, ctx context.Context, projectID int64) (Item, error) {
	t.Helper()
	return w.r.CreateItem(ctx, ItemInput{ColumnID: w.column(t, projectID), ProjectID: &projectID, Title: "t"})
}

func (w limitsWorld) item(t *testing.T, projectID int64) Item {
	t.Helper()
	item, err := w.createItem(t, t.Context(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func (w limitsWorld) attach(u User, itemID int64) error {
	return w.attachWith(context.Background(), NewMemoryBlobStorage(), u, itemID)
}

func (w limitsWorld) attachWith(ctx context.Context, blobs BlobStorage, u User, itemID int64) error {
	_, err := w.r.CreateAttachment(asUser(ctx, u), blobs, itemID, "description", nil, "a.png", "image/png",
		int64(len(pngBytes())), bytes.NewReader(pngBytes()), &u.ID)
	return err
}

func (w limitsWorld) sendImage(u User, projectID int64) error {
	_, err := w.r.CreateProjectAIChatImage(asUser(context.Background(), u), projectID, u.ID, "image/png", pngBytes())
	return err
}

// asUser is a request of u. The access is open: u was read before the projects of the test were made.
func asUser(ctx context.Context, u User) context.Context {
	return withProjectAccess(withUser(ctx, u), allProjects())
}
