package kanban

import (
	"context"
	"errors"
	"testing"
)

// checkProjectAIChatImageMeta is the contract of GetProjectAIChatImageMeta, run against the memory
// repository and MySQL: only the owner (project × user) reads the row, and nothing of the body.
func checkProjectAIChatImageMeta(t *testing.T, repo Repository, projectA, projectB, userA, userB int64) {
	t.Helper()
	ctx := context.Background()
	img, err := repo.CreateProjectAIChatImage(ctx, projectA, userA, "image/png", pngBytes())
	if err != nil {
		t.Fatal(err)
	}
	meta, err := repo.GetProjectAIChatImageMeta(ctx, projectA, userA, img.ID)
	if err != nil {
		t.Fatal(err)
	}
	if meta.ID != img.ID || meta.ProjectID != projectA || meta.UserID != userA || meta.ContentType != "image/png" ||
		meta.MessageID != nil || meta.CreatedAt.IsZero() {
		t.Fatalf("meta=%+v", meta)
	}
	for name, call := range map[string]func() (ProjectAIChatImageMeta, error){
		"another user": func() (ProjectAIChatImageMeta, error) {
			return repo.GetProjectAIChatImageMeta(ctx, projectA, userB, img.ID)
		},
		"another project": func() (ProjectAIChatImageMeta, error) {
			return repo.GetProjectAIChatImageMeta(ctx, projectB, userA, img.ID)
		},
		"missing id": func() (ProjectAIChatImageMeta, error) {
			return repo.GetProjectAIChatImageMeta(ctx, projectA, userA, img.ID+999)
		},
		"zero id": func() (ProjectAIChatImageMeta, error) { return repo.GetProjectAIChatImageMeta(ctx, projectA, userA, 0) },
	} {
		if _, err := call(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: err=%v want ErrNotFound", name, err)
		}
	}
}

func TestProjectAIChatImageMetaMemory(t *testing.T) {
	f := newToolFixture(t)
	checkProjectAIChatImageMeta(t, f.repo, 1, f.other.ID, f.admin.ID, f.member.ID)
}

func TestProjectAIChatImageMetaMySQL(t *testing.T) {
	repo := MySQLRepository{DB: mysqlTestDB(t, "")}
	admin, err := repo.GetUserByLoginName(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	member, other := mysqlSecondUserAndProject(t, repo)
	checkProjectAIChatImageMeta(t, repo, 1, other.ID, admin.ID, member.ID)
}
