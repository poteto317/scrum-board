package kanban

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	projectAPIKeyPrefix = "sbk_p_"
	apiKeyPrefix        = "sbk_"
	apiKeyRandBytes     = 32
	apiKeyPrefixLen     = 12 // first 12 characters for display and rate limiting
	apiKeyNameMaxRunes  = 80
)

// Keep in sync with database/init/001_schema.sql (user_api_keys).
const userAPIKeysDDL = `CREATE TABLE IF NOT EXISTS user_api_keys (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  project_id BIGINT NULL,
  name VARCHAR(80) NOT NULL,
  key_prefix VARCHAR(16) NOT NULL,
  key_hash CHAR(64) NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  last_used_at DATETIME(3) NULL,
  revoked_at DATETIME(3) NULL,
  CONSTRAINT fk_user_api_keys_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
  UNIQUE KEY uq_user_api_keys_hash (key_hash),
  INDEX user_api_keys_user_id (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// APIKey is a stored user API key row (never includes plaintext).
type APIKey struct {
	ProjectID  int64 // Zero denotes an unrestricted key.
	ID         int64
	UserID     int64
	Name       string
	KeyPrefix  string
	KeyHash    string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// APIKeyPublic is the list JSON shape (no hash, no plaintext).
type APIKeyPublic struct {
	ProjectID  int64      `json:"projectId,omitempty"`
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"keyPrefix"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// APIKeyCreated is returned once on mint (includes plaintext apiKey).
type APIKeyCreated struct {
	ProjectID int64     `json:"projectId,omitempty"`
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	KeyPrefix string    `json:"keyPrefix"`
	APIKey    string    `json:"apiKey"`
	CreatedAt time.Time `json:"createdAt"`
}

func (k APIKey) Public() APIKeyPublic {
	return APIKeyPublic{
		ID: k.ID, ProjectID: k.ProjectID,
		Name:       k.Name,
		KeyPrefix:  k.KeyPrefix,
		CreatedAt:  k.CreatedAt,
		LastUsedAt: k.LastUsedAt,
	}
}

func hashAPIKeyPlaintext(plaintext string) string {
	// Older servers hash the literal key and cannot enforce a project scope.
	if strings.HasPrefix(plaintext, projectAPIKeyPrefix) {
		plaintext = "project-api-key\x00" + plaintext
	}
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

func generateAPIKeyPlaintext(projectID int64) (plaintext, prefix string, err error) {
	var b [apiKeyRandBytes]byte
	if _, err = rand.Read(b[:]); err != nil {
		return "", "", err
	}
	base := apiKeyPrefix
	if projectID > 0 {
		base = projectAPIKeyPrefix
	}
	plaintext = base + hex.EncodeToString(b[:])
	prefix = plaintext[:apiKeyPrefixLen]
	return plaintext, prefix, nil
}

func validateAPIKeyName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > apiKeyNameMaxRunes {
		return ErrInvalidUserInput
	}
	return nil
}

// CreateAPIKey mints a new key for userID. Plaintext is returned once; only the hash is stored. ErrAPIKeyLimit: the
// person has too many (see api_key_limit.go).
func (r MySQLRepository) CreateAPIKey(ctx context.Context, userID int64, name string) (APIKeyCreated, error) {
	return r.createAPIKey(ctx, userID, 0, name)
}

func (r MySQLRepository) CreateProjectAPIKey(ctx context.Context, userID, projectID int64, name string) (APIKeyCreated, error) {
	if projectID <= 0 {
		return APIKeyCreated{}, ErrInvalidUserInput
	}
	if !projectAccessFrom(ctx).allows(projectID) {
		return APIKeyCreated{}, ErrNotFound
	}
	return r.createAPIKey(ctx, userID, projectID, name)
}

func (r MySQLRepository) createAPIKey(ctx context.Context, userID, projectID int64, name string) (APIKeyCreated, error) {
	name = strings.TrimSpace(name)
	if err := validateAPIKeyName(name); err != nil {
		return APIKeyCreated{}, err
	}
	plaintext, prefix, err := generateAPIKeyPlaintext(projectID)
	if err != nil {
		return APIKeyCreated{}, err
	}
	hash := hashAPIKeyPlaintext(plaintext)
	var id int64
	var createdAt time.Time
	err = withTx(ctx, r.DB, func(tx *sql.Tx) (err error) {
		if err := lockAPIKeyRoom(ctx, tx, userID); err != nil {
			return err
		}
		if err := pruneRevokedAPIKeys(ctx, tx, userID); err != nil {
			return err
		}
		id, createdAt, err = insertAPIKey(ctx, tx, userID, projectID, name, prefix, hash)
		return err
	})
	if err != nil {
		return APIKeyCreated{}, err
	}
	return APIKeyCreated{
		ID: id, ProjectID: projectID,
		Name:      name,
		KeyPrefix: prefix,
		APIKey:    plaintext,
		CreatedAt: createdAt,
	}, nil
}

// insertAPIKey stores a key. ErrNotFound: there is no such project. The project is read without a lock: creating
// a project locks projects before users, and the caller holds the users row. A key for a project that is deleted
// meanwhile cannot be used, as one issued just before.
func insertAPIKey(ctx context.Context, tx *sql.Tx, userID, projectID int64, name, prefix, hash string) (id int64, createdAt time.Time, err error) {
	if projectID != 0 {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE id = ?)`, projectID).Scan(&exists); err != nil {
			return 0, time.Time{}, err
		}
		if !exists {
			return 0, time.Time{}, ErrNotFound
		}
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO user_api_keys (user_id, name, key_prefix, key_hash, project_id)
VALUES (?, ?, ?, ?, NULLIF(?, 0))`, userID, name, prefix, hash, projectID)
	if err != nil {
		return 0, time.Time{}, err
	}
	if id, err = res.LastInsertId(); err != nil {
		return 0, time.Time{}, err
	}
	err = tx.QueryRowContext(ctx, `SELECT created_at FROM user_api_keys WHERE id = ?`, id).Scan(&createdAt)
	return id, createdAt, err
}

// ListAPIKeys returns non-revoked keys for userID (newest first).
func (r MySQLRepository) ListAPIKeys(ctx context.Context, userID int64) ([]APIKey, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT id, user_id, COALESCE(project_id, 0), name, key_prefix, key_hash, created_at, last_used_at, revoked_at
  FROM user_api_keys
 WHERE user_id = ? AND revoked_at IS NULL
 ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeAPIKey soft-deletes a key owned by userID. Unknown/other-user → ErrNotFound.
func (r MySQLRepository) RevokeAPIKey(ctx context.Context, userID, keyID int64) error {
	res, err := r.DB.ExecContext(ctx, `
UPDATE user_api_keys SET revoked_at = UTC_TIMESTAMP(3)
 WHERE id = ? AND user_id = ? AND revoked_at IS NULL`, keyID, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// revokeAPIKeysForUser revokes every active key of userID inside tx, the transaction that also touches the user row
// and the sessions, so a credential change never leaves its keys behind. It updates only rows with
// revoked_at IS NULL, so an earlier revoked_at is kept, and having no keys is not an error (unlike RevokeAPIKey,
// which reports ErrNotFound).
func revokeAPIKeysForUser(ctx context.Context, tx *sql.Tx, userID int64) error {
	_, err := tx.ExecContext(ctx, `
UPDATE user_api_keys SET revoked_at = UTC_TIMESTAMP(3)
 WHERE user_id = ? AND revoked_at IS NULL`, userID)
	return err
}

// UserByAPIKeyHash looks up a non-revoked key by SHA-256 hex of the plaintext.
// Returns ErrUnauthorized when missing/revoked; caller still checks user.Disabled.
func (r MySQLRepository) UserByAPIKeyHash(ctx context.Context, keyHash string) (User, APIKey, error) {
	row := r.DB.QueryRowContext(ctx, `
SELECT `+userSelectColsAliased("u")+`,
       k.id, k.user_id, COALESCE(k.project_id, 0), k.name, k.key_prefix, k.key_hash, k.created_at, k.last_used_at, k.revoked_at
  FROM user_api_keys k
  JOIN users u ON u.id = k.user_id
 WHERE k.key_hash = ? AND k.revoked_at IS NULL
 AND (k.project_id IS NULL OR EXISTS (SELECT 1 FROM projects WHERE id = k.project_id))`, keyHash)
	u, k, err := scanUserAndAPIKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, APIKey{}, ErrUnauthorized
	}
	if err != nil {
		return User{}, APIKey{}, err
	}
	if u, err = r.withProjectAccess(ctx, u); err != nil {
		return User{}, APIKey{}, err
	}
	if k.ProjectID != 0 && !u.canAccessProject(k.ProjectID) {
		return User{}, APIKey{}, ErrUnauthorized
	}
	return u, k, nil
}

// TouchAPIKeyLastUsed updates last_used_at (best-effort from middleware).
func (r MySQLRepository) TouchAPIKeyLastUsed(ctx context.Context, keyID int64, now time.Time) error {
	_, err := r.DB.ExecContext(ctx, `
UPDATE user_api_keys SET last_used_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UTC(), keyID)
	return err
}

type apiKeyScanner interface {
	Scan(dest ...any) error
}

func apiKeyScanDest(k *APIKey, lastUsed, revoked *sql.NullTime) []any {
	return []any{&k.ID, &k.UserID, &k.ProjectID, &k.Name, &k.KeyPrefix, &k.KeyHash, &k.CreatedAt, lastUsed, revoked}
}

func applyAPIKeyScan(k *APIKey, lastUsed, revoked sql.NullTime) {
	if lastUsed.Valid {
		t := lastUsed.Time
		k.LastUsedAt = &t
	}
	if revoked.Valid {
		t := revoked.Time
		k.RevokedAt = &t
	}
}

func scanAPIKey(s apiKeyScanner) (APIKey, error) {
	var k APIKey
	var lastUsed, revoked sql.NullTime
	if err := s.Scan(apiKeyScanDest(&k, &lastUsed, &revoked)...); err != nil {
		return APIKey{}, err
	}
	applyAPIKeyScan(&k, lastUsed, revoked)
	return k, nil
}

// scanUserAndAPIKey reads a JOIN row: userSelectCols then API key columns.
func scanUserAndAPIKey(s userScanner) (User, APIKey, error) {
	var u User
	var disabled int
	var firebase sql.NullString
	var k APIKey
	var lastUsed, revoked sql.NullTime
	dest := append(userScanDest(&u, &disabled, &firebase), apiKeyScanDest(&k, &lastUsed, &revoked)...)
	if err := s.Scan(dest...); err != nil {
		return User{}, APIKey{}, err
	}
	applyUserScan(&u, disabled, firebase)
	applyAPIKeyScan(&k, lastUsed, revoked)
	return u, k, nil
}
