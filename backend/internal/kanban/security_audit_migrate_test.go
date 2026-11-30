package kanban

import (
	"context"
	"testing"
)

func TestInitializeSecurityAuditEventsIdempotentMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := r.InitializeSecurityAuditEvents(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := db.QueryRow(`
SELECT COUNT(*) FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'security_audit_events'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("table missing: count=%d err=%v", n, err)
	}
}