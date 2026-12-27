package kanban

import (
	"context"
	"slices"
	"testing"
)

func TestMySQLProjectPlatforms(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	mustInit(t, r)
	mustExec(t, db, "ALTER TABLE projects DROP COLUMN platforms")
	if err := r.InitializeProjects(ctx); err != nil {
		t.Fatal(err)
	}
	projects, err := r.ListProjects(ctx)
	if err != nil || len(projects) == 0 || projects[0].Platforms == nil || len(projects[0].Platforms) != 0 {
		t.Fatalf("migration: %+v, %v", projects, err)
	}
	other, err := r.CreateProject(ctx, "new")
	if err != nil || other.Platforms == nil || len(other.Platforms) != 0 {
		t.Fatalf("create: %+v, %v", other, err)
	}
	want := []string{"Web", "Android", "iOS", "iPadOS", "Windows", "Mac", "Linux"}
	p, err := r.PatchProject(ctx, other.ID, ProjectPatch{
		Platforms: []string{"Linux", "Mac", "Windows", "iPadOS", "iOS", "Android", "Web"},
	})
	if err != nil || !slices.Equal(p.Platforms, want) {
		t.Fatalf("set: %+v, %v", p, err)
	}
	if err := r.InitializeProjects(ctx); err != nil {
		t.Fatal(err)
	}
	name := "renamed"
	p, err = r.PatchProject(ctx, other.ID, ProjectPatch{Name: &name})
	if err != nil || p.Name != name || !slices.Equal(p.Platforms, want) {
		t.Fatalf("rename: %+v, %v", p, err)
	}
	if _, err := r.PatchProject(ctx, other.ID, ProjectPatch{Platforms: []string{"Web,Mac"}}); err == nil {
		t.Fatal("accepted a platform containing the storage separator")
	}
	projects, err = r.ListProjects(ctx)
	if err != nil || len(projects) != 2 || len(projects[0].Platforms) != 0 || !slices.Equal(projects[1].Platforms, want) {
		t.Fatalf("list: %+v, %v", projects, err)
	}
	p, err = r.PatchProject(ctx, other.ID, ProjectPatch{Platforms: []string{}})
	if err != nil || p.Platforms == nil || len(p.Platforms) != 0 {
		t.Fatalf("clear: %+v, %v", p, err)
	}
}
