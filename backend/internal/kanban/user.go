package kanban

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	RoleAdmin  = "admin"
	RoleMember = "member"

	BcryptCost = 10

	// MinPasswordLength is enforced on create and password change (not on login).
	MinPasswordLength    = 8
	maxDisplayNameLength = 80

	SessionCookieName = "sb_session"
	SessionTTL        = 14 * 24 * time.Hour

	// HandlerTestSessionID is seeded for unit/integration HTTP tests.
	HandlerTestSessionID = "handler-test-session"
)

var (
	ErrUnauthorized            = errors.New("unauthorized")
	ErrLastAdmin               = errors.New("last admin")
	ErrSelfDisable             = errors.New("self disable")
	ErrLoginNameTaken          = errors.New("login name taken")
	ErrInvalidUserInput        = errors.New("invalid user input")
	ErrPasswordEqualsEdgeBasic = errors.New("password equals edge basic")
	ErrCurrentPassword         = errors.New("current password")
	ErrAuthSeed                = errors.New("auth seed")
)

// User is a workspace account (password hash never leaves the repository layer in JSON).
type User struct {
	ID                int64     `json:"id"`
	LoginName         string    `json:"loginName"`
	DisplayName       string    `json:"displayName"`
	PasswordHash      string    `json:"-"`
	Role              string    `json:"role"`
	Disabled          bool      `json:"disabled"`
	PasswordChangedAt time.Time `json:"-"`
	FirebaseUID       *string   `json:"-"`
	CreatedAt         time.Time `json:"-"`
	UpdatedAt         time.Time `json:"-"`
	// Trial is set for a temporary account, by the lookup of a session only (UserBySessionID): nothing else
	// logs one in.
	Trial *Trial `json:"-"`
	// trialProjects are what an admin does not see. Read like memberOf.
	trialProjects map[int64]struct{}
	// memberOf is read only by the authentication lookups (UserBySessionID, UserByAPIKeyHash).
	// Elsewhere it is empty: ask canAccessProject only about the caller.
	memberOf projectAccess
}

// UserPublic is the list/me JSON shape (no password).
type UserPublic struct {
	ID              int64  `json:"id"`
	LoginName       string `json:"loginName"`
	DisplayName     string `json:"displayName"`
	Role            string `json:"role,omitempty"` // left out when the caller may not know it
	Disabled        bool   `json:"disabled"`
	PasswordExpired bool   `json:"passwordExpired"`
	TrialEndsAt     string `json:"trialEndsAt,omitempty"` // RFC 3339; only for a trial
}

func (u User) Public() UserPublic {
	pub := UserPublic{
		ID:          u.ID,
		LoginName:   u.LoginName,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Disabled:    u.Disabled,
	}
	if u.Trial != nil {
		pub.TrialEndsAt = u.Trial.EndsAt.UTC().Format(time.RFC3339)
	}
	return pub
}

// Session is a DB-backed login cookie row.
type Session struct {
	ID        string
	UserID    int64
	ExpiresAt time.Time
	CreatedAt time.Time
}

// UserCreateInput is POST /api/users body (role optional → member).
type UserCreateInput struct {
	LoginName   string
	Password    string
	DisplayName string
	Role        string // empty → member
}

// UserPatch is PATCH /api/users/{id} (nil = omit).
type UserPatch struct {
	DisplayName *string
	Role        *string
	Disabled    *bool
	Password    *string
	// FirebaseUIDPresent distinguishes omit from explicit null (clear).
	FirebaseUIDPresent bool
	FirebaseUID        *string // when Present and nil → SQL NULL; when Present and non-nil → set
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return "", ErrInvalidUserInput
	}
	return string(b), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// loginDummyHash is compared when the login name is missing or disabled so timing
// does not reveal account existence (same bcrypt cost as a wrong password).
var loginDummyHash string

func init() {
	h, err := bcrypt.GenerateFromPassword([]byte("login-timing-dummy-v1"), BcryptCost)
	if err != nil {
		panic("login dummy hash: " + err.Error())
	}
	loginDummyHash = string(h)
}

// loginPasswordHash picks the bcrypt hash for a login attempt.
func loginPasswordHash(user User, lookupErr error) string {
	if lookupErr == nil && !user.Disabled {
		return user.PasswordHash
	}
	return loginDummyHash
}

func newSessionID() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// sessionIDHash returns hex(SHA-256(raw)) for DB storage. Cookie keeps raw; Trim is not applied.
func sessionIDHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// sessionExpired reports whether expiresAt is at or before now (same as SQL expires_at <= ?).
func sessionExpired(expiresAt, now time.Time) bool {
	return !expiresAt.After(now)
}

func (r MySQLRepository) CountUsers(ctx context.Context) (int64, error) {
	var n int64
	err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

const userSelectCols = `id, login_name, display_name, password_hash, role, disabled, password_changed_at, firebase_uid, created_at, updated_at`

// userSelectColsAliased prefixes each userSelectCols column with alias+"." for JOINs.
func userSelectColsAliased(alias string) string {
	parts := strings.Split(userSelectCols, ", ")
	for i, p := range parts {
		parts[i] = alias + "." + p
	}
	return strings.Join(parts, ", ")
}

// ListUsers leaves out the trials.
func (r MySQLRepository) ListUsers(ctx context.Context) ([]User, error) {
	return r.queryUsers(ctx, `SELECT `+userSelectCols+` FROM users
 WHERE NOT `+trialUserSQL("users.id")+` ORDER BY id`)
}

// queryUsers runs a query that selects userSelectCols.
func (r MySQLRepository) queryUsers(ctx context.Context, query string, args ...any) ([]User, error) {
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (r MySQLRepository) GetUser(ctx context.Context, id int64) (User, error) {
	row := r.DB.QueryRowContext(ctx, `
SELECT `+userSelectCols+`
  FROM users WHERE id = ?`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (r MySQLRepository) GetUserByLoginName(ctx context.Context, loginName string) (User, error) {
	row := r.DB.QueryRowContext(ctx, `
SELECT `+userSelectCols+`
  FROM users WHERE login_name = ?`, loginName)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (r MySQLRepository) UserByFirebaseUID(ctx context.Context, firebaseUID string) (User, error) {
	firebaseUID = strings.TrimSpace(firebaseUID)
	if firebaseUID == "" {
		return User{}, ErrNotFound
	}
	row := r.DB.QueryRowContext(ctx, `
SELECT `+userSelectCols+`
  FROM users WHERE firebase_uid = ?`, firebaseUID)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (r MySQLRepository) CreateUser(ctx context.Context, in UserCreateInput) (User, error) {
	in.LoginName = strings.TrimSpace(in.LoginName)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	role := in.Role
	if role == "" {
		role = RoleMember
	}
	if err := validateUserCreate(in, role); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	in.Role = role
	id, err := insertUser(ctx, r.DB, in, hash)
	if err != nil {
		return User{}, err
	}
	return r.GetUser(ctx, id)
}

type sqlExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// insertUser adds the row of a validated account and returns its id. in.Password is not used.
func insertUser(ctx context.Context, e sqlExecer, in UserCreateInput, passwordHash string) (int64, error) {
	res, err := e.ExecContext(ctx, `
INSERT INTO users (login_name, display_name, password_hash, role, disabled, password_changed_at)
VALUES (?, ?, ?, ?, 0, UTC_TIMESTAMP(6))`, in.LoginName, in.DisplayName, passwordHash, in.Role)
	if err != nil {
		if isDuplicateKey(err) {
			return 0, ErrLoginNameTaken
		}
		return 0, err
	}
	return res.LastInsertId()
}

func (r MySQLRepository) ChangeOwnPassword(ctx context.Context, userID int64, currentPassword, newPassword string, now time.Time) (User, error) {
	if currentPassword == "" || newPassword == "" {
		return User{}, ErrInvalidUserInput
	}
	if err := validatePasswordAssignment(newPassword, os.Getenv); err != nil {
		return User{}, err
	}
	newHash, err := HashPassword(newPassword)
	if err != nil {
		return User{}, err
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()
	row := tx.QueryRowContext(ctx, `
SELECT `+userSelectCols+`
  FROM users WHERE id=? FOR UPDATE`, userID)
	cur, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, err
	}
	// Always compare once (L-085); do not short-circuit on other conditions first.
	if !CheckPassword(cur.PasswordHash, currentPassword) {
		return User{}, ErrCurrentPassword
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=?, password_changed_at=?, updated_at=? WHERE id=?`, newHash, now.UTC(), now.UTC(), userID); err != nil {
		return User{}, err
	}
	if err := revokeCredentialsForUser(ctx, tx, userID); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return r.GetUser(ctx, userID)
}

func (r MySQLRepository) UpdateUser(ctx context.Context, id int64, patch UserPatch, actorID int64) (User, error) {
	var newHash string
	passwordChanged := false
	if patch.Password != nil {
		if *patch.Password == "" {
			return User{}, ErrInvalidUserInput
		}
		if err := validatePasswordAssignment(*patch.Password, os.Getenv); err != nil {
			return User{}, err
		}
		hash, err := HashPassword(*patch.Password)
		if err != nil {
			return User{}, err
		}
		newHash = hash
		passwordChanged = true
	}

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `
SELECT `+userSelectCols+`
  FROM users WHERE id=? FOR UPDATE`, id)
	cur, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, err
	}
	if err := notTrialUser(ctx, tx, id); err != nil {
		return User{}, err
	}
	next := cur
	if patch.DisplayName != nil {
		name := strings.TrimSpace(*patch.DisplayName)
		if name == "" || len([]rune(name)) > maxDisplayNameLength {
			return User{}, ErrInvalidUserInput
		}
		next.DisplayName = name
	}
	if patch.Role != nil {
		if *patch.Role != RoleAdmin && *patch.Role != RoleMember {
			return User{}, ErrInvalidUserInput
		}
		next.Role = *patch.Role
	}
	if patch.Disabled != nil {
		next.Disabled = *patch.Disabled
	}
	if patch.FirebaseUIDPresent {
		if patch.FirebaseUID != nil {
			uid := strings.TrimSpace(*patch.FirebaseUID)
			if uid == "" || len(uid) > 128 {
				return User{}, ErrInvalidUserInput
			}
			next.FirebaseUID = &uid
		} else {
			next.FirebaseUID = nil
		}
	}
	passChangedAt := cur.PasswordChangedAt
	if passwordChanged {
		next.PasswordHash = newHash
		passChangedAt = time.Now().UTC()
		next.PasswordChangedAt = passChangedAt
	}
	if err := validateUserMutation(ctx, txAdminCounter{tx}, cur, next, actorID); err != nil {
		return User{}, err
	}
	_, err = tx.ExecContext(ctx, `
UPDATE users SET display_name=?, password_hash=?, role=?, disabled=?, password_changed_at=?, firebase_uid=? WHERE id=?`,
		next.DisplayName, next.PasswordHash, next.Role, boolToTiny(next.Disabled), passChangedAt.UTC(), nullableFirebaseUID(next.FirebaseUID), id)
	if err != nil {
		if isDuplicateKey(err) {
			return User{}, ErrInvalidUserInput
		}
		return User{}, err
	}
	if (next.Disabled && !cur.Disabled) || passwordChanged {
		// Disabling or resetting the password revokes the keys too; enabling the user again does not bring them back.
		if err := revokeCredentialsForUser(ctx, tx, id); err != nil {
			return User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return r.GetUser(ctx, id)
}

type txAdminCounter struct{ tx *sql.Tx }

// CountEnabledAdmins locks enabled admin rows so concurrent demotions cannot both pass last-admin checks.
func (c txAdminCounter) CountEnabledAdmins(ctx context.Context) (int64, error) {
	rows, err := c.tx.QueryContext(ctx, `
SELECT id FROM users WHERE role = ? AND disabled = 0 ORDER BY id FOR UPDATE`, RoleAdmin)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var n int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

func (r MySQLRepository) CountEnabledAdmins(ctx context.Context) (int64, error) {
	var n int64
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM users WHERE role = ? AND disabled = 0`, RoleAdmin).Scan(&n)
	return n, err
}

func (r MySQLRepository) CreateSession(ctx context.Context, userID int64, now time.Time) (Session, error) {
	id, err := newSessionID()
	if err != nil {
		return Session{}, err
	}
	exp := now.Add(SessionTTL)
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO sessions (id, user_id, expires_at) VALUES (?, ?, ?)`, sessionIDHash(id), userID, exp)
	if err != nil {
		return Session{}, err
	}
	return Session{ID: id, UserID: userID, ExpiresAt: exp, CreatedAt: now}, nil
}

func (r MySQLRepository) DeleteSession(ctx context.Context, id string) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sessionIDHash(id))
	return err
}

// revokeCredentialsForUser deletes every session and revokes every active API key of the user. It is the single
// place that knows which credentials a user has; callers pass a transaction that already locked the users row
// (lock order: users, then sessions, then user_api_keys).
func revokeCredentialsForUser(ctx context.Context, tx *sql.Tx, userID int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return revokeAPIKeysForUser(ctx, tx, userID)
}

// RevokeSessionsAndAPIKeysForUser signs the user out everywhere: it deletes every session and revokes every active
// API key in one transaction. The users row is locked first, the same order as ChangeOwnPassword and UpdateUser
// (users, then sessions, then user_api_keys). A user without keys or sessions is not an error.
func (r MySQLRepository) RevokeSessionsAndAPIKeysForUser(ctx context.Context, userID int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// The row may be missing (already deleted); there is then nothing to revoke and the deletes below are no-ops.
	if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id = ? FOR UPDATE`, userID); err != nil {
		return err
	}
	if err := revokeCredentialsForUser(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r MySQLRepository) DeleteSessionsForUser(ctx context.Context, userID int64) error {
	_, err := r.DB.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (r MySQLRepository) PurgeExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r MySQLRepository) UserBySessionID(ctx context.Context, sessionID string, now time.Time) (User, error) {
	row := r.DB.QueryRowContext(ctx, `
SELECT `+userSelectColsAliased("u")+`, t.created_at, t.expires_at
  FROM sessions s
  JOIN users u ON u.id = s.user_id
  LEFT JOIN trial_users t ON t.user_id = u.id
 WHERE s.id = ? AND s.expires_at > ? AND (t.expires_at IS NULL OR t.expires_at > ?)`, sessionIDHash(sessionID), now, now)
	var started, ends sql.NullTime
	u, err := scanUser(row, &started, &ends)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthorized
	}
	if err != nil {
		return User{}, err
	}
	if u.Disabled {
		return User{}, ErrUnauthorized
	}
	if ends.Valid {
		u.Trial = &Trial{StartedAt: started.Time, EndsAt: ends.Time}
	}
	return r.withProjectAccess(ctx, u)
}

type userScanner interface {
	Scan(dest ...any) error
}

func userScanDest(u *User, disabled *int, firebase *sql.NullString) []any {
	return []any{
		&u.ID, &u.LoginName, &u.DisplayName, &u.PasswordHash, &u.Role, disabled,
		&u.PasswordChangedAt, firebase, &u.CreatedAt, &u.UpdatedAt,
	}
}

func applyUserScan(u *User, disabled int, firebase sql.NullString) {
	u.Disabled = disabled != 0
	u.FirebaseUID = nullStringPtr(firebase)
}

// scanUser reads userSelectCols, and the columns selected after them into extra.
func scanUser(s userScanner, extra ...any) (User, error) {
	var u User
	var disabled int
	var firebase sql.NullString
	if err := s.Scan(append(userScanDest(&u, &disabled, &firebase), extra...)...); err != nil {
		return User{}, err
	}
	applyUserScan(&u, disabled, firebase)
	return u, nil
}

func nullableFirebaseUID(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func boolToTiny(v bool) int {
	if v {
		return 1
	}
	return 0
}

func isDuplicateKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "Duplicate")
}

func validatePasswordLength(password string) error {
	if len([]rune(password)) < MinPasswordLength {
		return ErrInvalidUserInput
	}
	return nil
}

// passwordEqualsEdgeBasic reports whether password equals AUTH_PASSWORD (no trim).
// Empty AUTH_PASSWORD means the check does not apply. getenv must be non-nil.
func passwordEqualsEdgeBasic(password string, getenv func(string) string) bool {
	basic := getenv("AUTH_PASSWORD")
	return basic != "" && password == basic
}

func rejectPasswordIfEqualsEdgeBasic(password string, getenv func(string) string) error {
	if passwordEqualsEdgeBasic(password, getenv) {
		return ErrPasswordEqualsEdgeBasic
	}
	return nil
}

// validatePasswordAssignment enforces length then edge-basic equality for create/update.
// Callers pass os.Getenv at the repository boundary; seed uses adminSeedCreds(getenv)
// with an injected getenv instead (tests/migrate). Helpers stay DI-friendly either way.
func validatePasswordAssignment(password string, getenv func(string) string) error {
	if err := validatePasswordLength(password); err != nil {
		return err
	}
	return rejectPasswordIfEqualsEdgeBasic(password, getenv)
}

func validateUserCreate(in UserCreateInput, role string) error {
	login := strings.TrimSpace(in.LoginName)
	display := strings.TrimSpace(in.DisplayName)
	if login == "" || display == "" || in.Password == "" {
		return ErrInvalidUserInput
	}
	if err := validatePasswordAssignment(in.Password, os.Getenv); err != nil {
		return err
	}
	if len([]rune(login)) > 80 || len([]rune(display)) > maxDisplayNameLength {
		return ErrInvalidUserInput
	}
	if role != RoleAdmin && role != RoleMember {
		return ErrInvalidUserInput
	}
	return nil
}

type adminCounter interface {
	CountEnabledAdmins(ctx context.Context) (int64, error)
}

func validateUserMutation(ctx context.Context, counter adminCounter, cur, next User, actorID int64) error {
	if next.Disabled && actorID == cur.ID {
		return ErrSelfDisable
	}
	losingAdmin := cur.Role == RoleAdmin && !cur.Disabled &&
		(next.Disabled || next.Role != RoleAdmin)
	if !losingAdmin {
		return nil
	}
	n, err := counter.CountEnabledAdmins(ctx)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// adminSeedCreds reads env for an empty-users admin seed. AUTH_USER is TrimSpace'd;
// passwords are not trimmed. AUTH_PASSWORD is never returned as the admin password.
func adminSeedCreds(getenv func(string) string) (login, adminPass string, err error) {
	login = strings.TrimSpace(getenv("AUTH_USER"))
	adminPass = getenv("ADMIN_INITIAL_PASSWORD")
	if login == "" || adminPass == "" {
		return "", "", fmt.Errorf("%w: AUTH_USER and ADMIN_INITIAL_PASSWORD are required when users is empty", ErrAuthSeed)
	}
	if passwordEqualsEdgeBasic(adminPass, getenv) {
		return "", "", fmt.Errorf("%w: ADMIN_INITIAL_PASSWORD must differ from AUTH_PASSWORD", ErrAuthSeed)
	}
	return login, adminPass, nil
}

// SeedAdminFromEnv creates one admin from AUTH_USER/ADMIN_INITIAL_PASSWORD when users is empty.
// When users > 0, env may be missing (seed is a no-op). When users == 0, AUTH_USER and
// ADMIN_INITIAL_PASSWORD are required. AUTH_PASSWORD is never used as the seed hash material;
// if both passwords are non-empty and equal, seeding fails so Basic credentials cannot log in as admin.
func (r MySQLRepository) SeedAdminFromEnv(ctx context.Context, getenv func(string) string) error {
	n, err := r.CountUsers(ctx)
	if err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if n > 0 {
		return nil
	}
	user, adminPass, err := adminSeedCreds(getenv)
	if err != nil {
		return err
	}
	if err := validatePasswordLength(adminPass); err != nil {
		return fmt.Errorf("%w: ADMIN_INITIAL_PASSWORD must be at least %d characters", ErrAuthSeed, MinPasswordLength)
	}
	hash, err := HashPassword(adminPass)
	if err != nil {
		return fmt.Errorf("%w: password hash failed", ErrAuthSeed)
	}
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO users (login_name, display_name, password_hash, role, disabled)
VALUES (?, ?, ?, ?, 0)`, user, user, hash, RoleAdmin)
	if err != nil {
		return fmt.Errorf("%w: insert admin failed", ErrAuthSeed)
	}
	return nil
}
