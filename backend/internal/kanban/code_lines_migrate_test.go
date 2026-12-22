package kanban

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestCodeLineRecordsDDLMatchesSchemaSQL(t *testing.T) {
	schema, err := os.ReadFile("../../../database/init/001_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(squashSQL(string(schema)), squashSQL(codeLineRecordsDDL)) {
		t.Fatal("database/init/001_schema.sql must contain the same code_line_records DDL as codeLineRecordsDDL")
	}
}

func TestInitializeCodeLineRecordsIdempotent(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	for range 2 {
		if err := r.InitializeCodeLineRecords(ctx); err != nil {
			t.Fatal(err)
		}
	}
	assertIndex(t, r, "code_line_records", "code_line_records_project_created")
	assertFK(t, r, "code_line_records", "fk_code_line_records_project")
}
