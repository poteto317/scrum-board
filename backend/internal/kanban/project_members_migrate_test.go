package kanban

import (
	"sync"
	"testing"
)

// A database from before this migration, a half migrated one and a new one (001_schema.sql) all end
// up with the same tables, and running it again changes nothing.
func TestInitializeProjectMembersMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	wantProjects, wantMembers := tableShape(t, db, "projects"), tableShape(t, db, "project_members")

	for _, tc := range []struct {
		name string
		undo []string
	}{
		{"already migrated", nil},
		{"before the migration", []string{
			`DROP TABLE project_members`,
			`ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`,
			`ALTER TABLE projects DROP COLUMN created_by_user_id`,
		}},
		{"stopped after the column", []string{
			`DROP TABLE project_members`,
			`ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`,
			`ALTER TABLE projects DROP INDEX fk_projects_created_by`,
		}},
		{"stopped before the table", []string{`DROP TABLE project_members`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, q := range tc.undo {
				mustExec(t, db, q)
			}
			if err := r.InitializeProjectMembers(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := tableShape(t, db, "projects"); got != wantProjects {
				t.Errorf("projects =\n%s\nwant\n%s", got, wantProjects)
			}
			if got := tableShape(t, db, "project_members"); got != wantMembers {
				t.Errorf("project_members =\n%s\nwant\n%s", got, wantMembers)
			}
		})
	}
}

func TestInitializeProjectMembersConcurrentStartsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	mustExec(t, db, `DROP TABLE project_members`)
	mustExec(t, db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
	mustExec(t, db, `ALTER TABLE projects DROP COLUMN created_by_user_id`)

	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = r.InitializeProjectMembers(t.Context()) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("start %d: %v", i, err)
		}
	}
}
