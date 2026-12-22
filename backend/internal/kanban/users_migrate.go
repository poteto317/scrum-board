package kanban

import (
	"context"
	"fmt"
	"time"
)

// Keep in sync with database/init/001_schema.sql (users).
const usersDDL = `CREATE TABLE IF NOT EXISTS users (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  login_name VARCHAR(80) NOT NULL,
  display_name VARCHAR(80) NOT NULL,
  password_hash VARCHAR(100) NOT NULL,
  role VARCHAR(16) NOT NULL,
  disabled TINYINT(1) NOT NULL DEFAULT 0,
  password_changed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  firebase_uid VARCHAR(128) NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  UNIQUE KEY uq_users_login_name (login_name),
  UNIQUE KEY uq_users_firebase_uid (firebase_uid),
  CONSTRAINT chk_users_role CHECK (role IN ('admin', 'member'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// Keep in sync with database/init/001_schema.sql (user_google_accounts).
const googleAccountsDDL = `CREATE TABLE IF NOT EXISTS user_google_accounts (
 user_id BIGINT NOT NULL PRIMARY KEY,
 subject VARBINARY(255) NOT NULL UNIQUE,
 CONSTRAINT fk_google_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB`

// Keep in sync with database/init/001_schema.sql (user_github_accounts).
const githubAccountsDDL = `CREATE TABLE IF NOT EXISTS user_github_accounts (
 user_id BIGINT NOT NULL PRIMARY KEY,
 github_id BIGINT NOT NULL UNIQUE,
 CONSTRAINT fk_github_accounts_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB`

// Keep in sync with database/init/001_schema.sql (sessions).
const sessionsDDL = `CREATE TABLE IF NOT EXISTS sessions (
  id VARCHAR(64) NOT NULL PRIMARY KEY,
  user_id BIGINT NOT NULL,
  expires_at DATETIME(6) NOT NULL,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
  INDEX sessions_user_id (user_id),
  INDEX sessions_expires_at (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeUsers creates the users table when missing (idempotent).
func (r MySQLRepository) InitializeUsers(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, usersDDL); err != nil {
		return fmt.Errorf("create users: %w", err)
	}
	if _, err := r.DB.ExecContext(ctx, googleAccountsDDL); err != nil {
		return fmt.Errorf("create user_google_accounts: %w", err)
	}
	if _, err := r.DB.ExecContext(ctx, githubAccountsDDL); err != nil {
		return fmt.Errorf("create user_github_accounts: %w", err)
	}
	if err := r.ensureUsersPasswordChangedAt(ctx); err != nil {
		return err
	}
	return r.ensureUsersFirebaseUID(ctx)
}

func (r MySQLRepository) ensureUsersPasswordChangedAt(ctx context.Context) error {
	var count int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'password_changed_at'`).Scan(&count)
	if err != nil {
		return fmt.Errorf("check users.password_changed_at: %w", err)
	}
	if count > 0 {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, `
ALTER TABLE users ADD COLUMN password_changed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)`); err != nil {
		return fmt.Errorf("add users.password_changed_at: %w", err)
	}
	if _, err = r.DB.ExecContext(ctx, `UPDATE users SET password_changed_at = created_at`); err != nil {
		return fmt.Errorf("backfill users.password_changed_at: %w", err)
	}
	return nil
}

func (r MySQLRepository) ensureUsersFirebaseUID(ctx context.Context) error {
	var count int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'firebase_uid'`).Scan(&count)
	if err != nil {
		return fmt.Errorf("check users.firebase_uid: %w", err)
	}
	if count == 0 {
		if _, err = r.DB.ExecContext(ctx, `
ALTER TABLE users ADD COLUMN firebase_uid VARCHAR(128) NULL`); err != nil {
			return fmt.Errorf("add users.firebase_uid: %w", err)
		}
	}
	return r.ensureUsersFirebaseUIDUnique(ctx)
}

// ensureUsersFirebaseUIDUnique adds uq_users_firebase_uid when the column exists without the UNIQUE key
// (e.g. ADD COLUMN succeeded but ADD UNIQUE failed, or the column was added manually).
func (r MySQLRepository) ensureUsersFirebaseUIDUnique(ctx context.Context) error {
	var idx int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND INDEX_NAME = 'uq_users_firebase_uid'`).Scan(&idx)
	if err != nil {
		return fmt.Errorf("check uq_users_firebase_uid: %w", err)
	}
	if idx > 0 {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, `
ALTER TABLE users ADD UNIQUE KEY uq_users_firebase_uid (firebase_uid)`); err != nil {
		return fmt.Errorf("add uq_users_firebase_uid: %w", err)
	}
	return nil
}

// InitializeSessions creates the sessions table when missing (idempotent).
func (r MySQLRepository) InitializeSessions(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, sessionsDDL); err != nil {
		return fmt.Errorf("create sessions: %w", err)
	}
	return nil
}

// InitializeUserAPIKeys creates the user_api_keys table when missing (idempotent).
func (r MySQLRepository) InitializeUserAPIKeys(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, userAPIKeysDDL); err != nil {
		return fmt.Errorf("create user_api_keys: %w", err)
	}
	exists, err := r.columnExists(ctx, "user_api_keys", "project_id")
	if err != nil {
		return err
	}
	if !exists {
		// Preserve the original scope after project deletion. NULL means unrestricted.
		if _, err := r.DB.ExecContext(ctx, "ALTER TABLE user_api_keys ADD COLUMN project_id BIGINT NULL"); err != nil {
			if ok, _ := r.columnExists(ctx, "user_api_keys", "project_id"); !ok {
				return fmt.Errorf("add user_api_keys.project_id: %w", err)
			}
		}
	}
	return nil
}

// Keep in sync with database/init/001_schema.sql (session_id_hash_v1).
const sessionIDHashMarkerDDL = `CREATE TABLE IF NOT EXISTS session_id_hash_v1 (
  applied_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// EnsureSessionIDsHashed deletes all sessions once when switching to hashed session IDs.
// Call immediately after InitializeSessions. Marker table session_id_hash_v1 records completion.
func (r MySQLRepository) EnsureSessionIDsHashed(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, sessionIDHashMarkerDDL); err != nil {
		return fmt.Errorf("create session_id_hash_v1: %w", err)
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_id_hash_v1`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return fmt.Errorf("clear sessions for hash migration: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO session_id_hash_v1 (applied_at) VALUES (?)`, time.Now().UTC()); err != nil {
		return fmt.Errorf("mark session hash migration: %w", err)
	}
	return tx.Commit()
}
