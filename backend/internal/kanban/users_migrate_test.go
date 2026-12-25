package kanban

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func dropUsersTables(t *testing.T, db *sql.DB) {
	t.Helper()
	mustExec(t, db, `DROP TABLE IF EXISTS weekly_reports`)
	mustExec(t, db, `DROP TABLE IF EXISTS security_audit_events`)
	mustExec(t, db, `DROP TABLE IF EXISTS item_acl_entries`)
	// project_ai_chat_images references project_ai_messages.
	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_chat_images`)
	// project_ai_proposals references project_ai_messages: it has to go before it.
	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_proposals`)
	// project_ai_messages references users (fk_project_ai_message_user): it has to go first.
	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_messages`)
	// project_ai_conversations references users too, and project_ai_messages references it.
	mustExec(t, db, `DROP TABLE IF EXISTS project_ai_conversations`)
	mustExec(t, db, `ALTER TABLE items DROP FOREIGN KEY fk_items_created_by`)
	mustExec(t, db, `ALTER TABLE projects DROP FOREIGN KEY fk_projects_created_by`)
	mustExec(t, db, `DROP TABLE IF EXISTS project_invitations, project_members`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_active_projects, user_hidden_projects`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_ai_daily_usage`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_signups`)
	mustExec(t, db, `DROP TABLE IF EXISTS trial_users`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_list_filters, user_header_menus`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_github_accounts, user_oauth_accounts`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_google_accounts`)
	mustExec(t, db, `DROP TABLE IF EXISTS user_api_keys`)
	mustExec(t, db, `DROP TABLE IF EXISTS sessions`)
	mustExec(t, db, `DROP TABLE IF EXISTS session_id_hash_v1`)
	mustExec(t, db, `DROP TABLE IF EXISTS users`)
}

func TestInitializeUsersAndSessionsIdempotentMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}

	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSessions(ctx); err != nil {
		t.Fatal(err)
	}
	var users, sessions int
	if err := db.QueryRow(`
SELECT COUNT(*) FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME='users'`).Scan(&users); err != nil || users != 1 {
		t.Fatalf("users missing: count=%d err=%v", users, err)
	}
	if err := db.QueryRow(`
SELECT COUNT(*) FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME='sessions'`).Scan(&sessions); err != nil || sessions != 1 {
		t.Fatalf("sessions missing: count=%d err=%v", sessions, err)
	}
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSessions(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureUsersFirebaseUIDAddsUniqueWhenColumnExistsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}

	// Simulate partial migrate: column kept, UNIQUE dropped.
	mustExec(t, db, `ALTER TABLE users DROP INDEX uq_users_firebase_uid`)
	var col, idxBefore int
	if err := db.QueryRow(`
SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'firebase_uid'`).Scan(&col); err != nil || col == 0 {
		t.Fatalf("precondition column present: col=%d err=%v", col, err)
	}
	if err := db.QueryRow(`
SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND INDEX_NAME = 'uq_users_firebase_uid'`).Scan(&idxBefore); err != nil || idxBefore != 0 {
		t.Fatalf("precondition unique missing: idx=%d err=%v", idxBefore, err)
	}

	if err := r.ensureUsersFirebaseUID(ctx); err != nil {
		t.Fatal(err)
	}
	var idxAfter int
	if err := db.QueryRow(`
SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND INDEX_NAME = 'uq_users_firebase_uid'`).Scan(&idxAfter); err != nil || idxAfter == 0 {
		t.Fatalf("unique must be added: idx=%d err=%v", idxAfter, err)
	}
	// Idempotent second pass.
	if err := r.ensureUsersFirebaseUID(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureSessionIDsHashedClearsOnceMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeProjectMembers(ctx); err != nil { // read with every session
		t.Fatal(err)
	}
	if err := r.InitializeTrialUsers(ctx); err != nil { // so is this
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO users (login_name, display_name, password_hash, role, disabled) VALUES ('u','u','x','admin',0)`)
	mustExec(t, db, `INSERT INTO sessions (id, user_id, expires_at) VALUES ('plaintext-session', 1, DATE_ADD(UTC_TIMESTAMP(6), INTERVAL 1 DAY))`)

	if err := r.EnsureSessionIDsHashed(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("after ensure sessions=%d err=%v", n, err)
	}
	sess, err := r.CreateSession(ctx, 1, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := db.QueryRow(`SELECT id FROM sessions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == sess.ID || stored != sessionIDHash(sess.ID) {
		t.Fatalf("stored=%q raw=%q hash=%q", stored, sess.ID, sessionIDHash(sess.ID))
	}
	now := time.Now().UTC()
	if _, err := r.UserBySessionID(ctx, sess.ID, now); err != nil {
		t.Fatalf("MySQL UserBySessionID raw cookie: %v", err)
	}
	if err := r.EnsureSessionIDsHashed(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("second ensure must keep hashed row: n=%d err=%v", n, err)
	}
}

func TestPurgeExpiredSessionsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.EnsureSessionIDsHashed(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeProjectMembers(ctx); err != nil { // read with every session
		t.Fatal(err)
	}
	if err := r.InitializeTrialUsers(ctx); err != nil { // so is this
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO users (login_name, display_name, password_hash, role, disabled) VALUES ('u','u','x','admin',0)`)
	now := time.Now().UTC()
	alive, err := r.CreateSession(ctx, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO sessions (id, user_id, expires_at) VALUES (?, 1, ?)`, sessionIDHash("edge"), now)
	mustExec(t, db, `INSERT INTO sessions (id, user_id, expires_at) VALUES (?, 1, ?)`, sessionIDHash("dead"), now.Add(-time.Minute))
	n, err := r.PurgeExpiredSessions(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("purged=%d want 2", n)
	}
	if _, err := r.UserBySessionID(ctx, alive.ID, now); err != nil {
		t.Fatalf("alive: %v", err)
	}
}

func TestSeedAdminFromEnvMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.InitializeSessions(ctx); err != nil {
		t.Fatal(err)
	}

	adminPlain := "seed-admin-password"
	basicPlain := "seed-basic-password"
	env := map[string]string{
		"AUTH_USER":               "seedadmin",
		"AUTH_PASSWORD":           basicPlain,
		"ADMIN_INITIAL_PASSWORD":  adminPlain,
	}
	getenv := func(k string) string { return env[k] }

	if err := r.SeedAdminFromEnv(ctx, getenv); err != nil {
		t.Fatal(err)
	}
	var n int
	var hash, role string
	var disabled int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT password_hash, role, disabled FROM users LIMIT 1`).Scan(&hash, &role, &disabled); err != nil {
		t.Fatal(err)
	}
	if n != 1 || role != RoleAdmin || disabled != 0 {
		t.Fatalf("seed row: n=%d role=%s disabled=%d", n, role, disabled)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(adminPlain)) != nil {
		t.Fatal("password hash does not match ADMIN_INITIAL_PASSWORD")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(basicPlain)) == nil {
		t.Fatal("hash must not match AUTH_PASSWORD")
	}
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil || cost != BcryptCost {
		t.Fatalf("bcrypt cost=%d err=%v want %d", cost, err, BcryptCost)
	}

	if err := r.SeedAdminFromEnv(ctx, getenv); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("re-seed grew users: n=%d err=%v", n, err)
	}
}

func TestSeedAdminFromEnvRequiresCredentialsWhenEmpty(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}

	err := r.SeedAdminFromEnv(ctx, func(string) string { return "" })
	if err == nil || !errors.Is(err, ErrAuthSeed) {
		t.Fatalf("want ErrAuthSeed, got %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "AUTH_USER") || !strings.Contains(msg, "ADMIN_INITIAL_PASSWORD") {
		t.Fatalf("want both AUTH_USER and ADMIN_INITIAL_PASSWORD in error, got %v", err)
	}

	// AUTH_USER+AUTH_PASSWORD set but ADMIN_INITIAL_PASSWORD empty must not fall back (L-462).
	env := map[string]string{"AUTH_USER": "u", "AUTH_PASSWORD": "basic-only-secret"}
	err = r.SeedAdminFromEnv(ctx, func(k string) string { return env[k] })
	if err == nil || !errors.Is(err, ErrAuthSeed) {
		t.Fatalf("want ErrAuthSeed when ADMIN_INITIAL_PASSWORD missing, got %v", err)
	}
	if !strings.Contains(err.Error(), "ADMIN_INITIAL_PASSWORD") {
		t.Fatalf("want ADMIN_INITIAL_PASSWORD in error, got %v", err)
	}
	if strings.Contains(err.Error(), "basic-only-secret") {
		t.Fatalf("error leaked secret material: %v", err)
	}
}

func TestSeedAdminFromEnvRejectsSameAsAUTHPassword(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}

	same := "shared-secret-value"
	env := map[string]string{
		"AUTH_USER":              "seedadmin",
		"AUTH_PASSWORD":          same,
		"ADMIN_INITIAL_PASSWORD": same,
	}
	err := r.SeedAdminFromEnv(ctx, func(k string) string { return env[k] })
	if err == nil || !errors.Is(err, ErrAuthSeed) {
		t.Fatalf("want ErrAuthSeed for identical passwords, got %v", err)
	}
	if !strings.Contains(err.Error(), "must differ") {
		t.Fatalf("want fixed differ message, got %v", err)
	}
	if strings.Contains(err.Error(), same) {
		t.Fatalf("error leaked password value: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("users should stay empty: n=%d err=%v", n, err)
	}
}

func TestSeedAdminFromEnvRejectsShortPassword(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"AUTH_USER":              "seedadmin",
		"AUTH_PASSWORD":          "basic-only-long",
		"ADMIN_INITIAL_PASSWORD": "1234567",
	}
	err := r.SeedAdminFromEnv(ctx, func(k string) string { return env[k] })
	if err == nil || !errors.Is(err, ErrAuthSeed) {
		t.Fatalf("want ErrAuthSeed for short password, got %v", err)
	}
	if strings.Contains(err.Error(), "1234567") {
		t.Fatalf("error leaked password: %v", err)
	}
}

func TestSeedAdminFromEnvWhitespaceOnlyPasswordSeeds(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}

	ws := "        " // 8 spaces (MinPasswordLength); not trimmed
	env := map[string]string{
		"AUTH_USER":              "seedadmin",
		"AUTH_PASSWORD":          "", // avoid same-value reject
		"ADMIN_INITIAL_PASSWORD": ws,
	}
	if err := r.SeedAdminFromEnv(ctx, func(k string) string { return env[k] }); err != nil {
		t.Fatalf("whitespace-only admin password should seed: %v", err)
	}
	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM users LIMIT 1`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(ws)) != nil {
		t.Fatal("hash must match untrimmed whitespace password")
	}
}

func TestSeedAdminFromEnvTrailingSpaceDiffersFromAUTHPassword(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}

	env := map[string]string{
		"AUTH_USER":              "seedadmin",
		"AUTH_PASSWORD":          "secret12",
		"ADMIN_INITIAL_PASSWORD": "secret12 ",
	}
	if err := r.SeedAdminFromEnv(ctx, func(k string) string { return env[k] }); err != nil {
		t.Fatalf("trailing-space difference should allow seed: %v", err)
	}
	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM users LIMIT 1`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("secret12 ")) != nil {
		t.Fatal("hash must match ADMIN_INITIAL_PASSWORD including trailing space")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("secret12")) == nil {
		t.Fatal("hash must not match AUTH_PASSWORD without trailing space")
	}
}

func TestAdminSeedCredsPure(t *testing.T) {
	login, pass, err := adminSeedCreds(func(k string) string {
		return map[string]string{
			"AUTH_USER":              "  admin  ",
			"AUTH_PASSWORD":          "basic",
			"ADMIN_INITIAL_PASSWORD": "admin-pass",
		}[k]
	})
	if err != nil || login != "admin" || pass != "admin-pass" {
		t.Fatalf("got login=%q pass=%q err=%v", login, pass, err)
	}
	_, _, err = adminSeedCreds(func(k string) string {
		return map[string]string{"AUTH_USER": "u", "AUTH_PASSWORD": "same", "ADMIN_INITIAL_PASSWORD": "same"}[k]
	})
	if err == nil || !errors.Is(err, ErrAuthSeed) {
		t.Fatalf("want ErrAuthSeed for same passwords, got %v", err)
	}
}

func TestSeedAdminFromEnvNoOpWhenUsersExistWithoutAUTH(t *testing.T) {
	db := mysqlTestDB(t, "")
	ctx := context.Background()
	r := MySQLRepository{DB: db}
	dropUsersTables(t, db)
	if err := r.InitializeUsers(ctx); err != nil {
		t.Fatal(err)
	}
	hash, err := HashPassword("already")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO users (login_name, display_name, password_hash, role, disabled) VALUES ('u','u',?, 'admin', 0)`, hash)

	if err := r.SeedAdminFromEnv(ctx, func(string) string { return "" }); err != nil {
		t.Fatalf("expected no-op success, got %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}
