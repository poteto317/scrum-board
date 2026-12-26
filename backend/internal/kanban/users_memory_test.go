package kanban

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"
)

func (m *memoryRepo) CountUsers(context.Context) (int64, error) {
	return int64(len(m.users)), nil
}

func (m *memoryRepo) ListUsers(context.Context) ([]User, error) {
	return slices.DeleteFunc(slices.Clone(m.users), func(u User) bool { return u.Trial != nil }), nil
}

func (m *memoryRepo) GetUser(_ context.Context, id int64) (User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (m *memoryRepo) GetUserByLoginName(_ context.Context, loginName string) (User, error) {
	for _, u := range m.users {
		if u.LoginName == loginName {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (m *memoryRepo) UserByFirebaseUID(_ context.Context, firebaseUID string) (User, error) {
	firebaseUID = strings.TrimSpace(firebaseUID)
	if firebaseUID == "" {
		return User{}, ErrNotFound
	}
	for _, u := range m.users {
		if u.FirebaseUID != nil && *u.FirebaseUID == firebaseUID {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func (m *memoryRepo) CreateUser(_ context.Context, in UserCreateInput) (User, error) {
	in.LoginName = strings.TrimSpace(in.LoginName)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	role := in.Role
	if role == "" {
		role = RoleMember
	}
	if err := validateUserCreate(in, role); err != nil {
		return User{}, err
	}
	for _, u := range m.users {
		if u.LoginName == in.LoginName {
			return User{}, ErrLoginNameTaken
		}
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	now := time.Now().UTC()
	id := m.nextUserID
	m.nextUserID++
	u := User{
		ID: id, LoginName: in.LoginName, DisplayName: in.DisplayName,
		PasswordHash: hash, Role: role, Disabled: false,
		PasswordChangedAt: now, CreatedAt: now, UpdatedAt: now,
	}
	m.users = append(m.users, u)
	return u, nil
}

type memorySignUp struct {
	userID   int64
	ipBucket string
	at       time.Time
}

func (m *memoryRepo) SignUpUser(ctx context.Context, in UserCreateInput, ipBucket string, quota AccountQuota, now time.Time) (User, error) {
	total, fromNetwork := 0, 0
	for _, s := range m.signups {
		if s.at.After(accountQuotaStart(now)) {
			total++
			if s.ipBucket == ipBucket {
				fromNetwork++
			}
		}
	}
	if err := signUpLedger.fits(quota, fromNetwork, total); err != nil {
		return User{}, err
	}
	var names []string
	for _, u := range m.users {
		names = append(names, u.LoginName)
	}
	if loginNameUnavailable(in.LoginName, names) {
		return User{}, ErrLoginNameTaken
	}
	in.Role = RoleMember
	u, err := m.CreateUser(ctx, in)
	if err == nil {
		m.signups = append(m.signups, memorySignUp{u.ID, ipBucket, now})
	}
	return u, err
}

func (m *memoryRepo) SignedUpThemselves(_ context.Context, userID int64) (bool, error) {
	return slices.ContainsFunc(m.signups, func(s memorySignUp) bool { return s.userID == userID }), m.signedUpErr
}

func (m *memoryRepo) ChangeOwnPassword(ctx context.Context, userID int64, currentPassword, newPassword string, now time.Time) (User, error) {
	if currentPassword == "" || newPassword == "" {
		return User{}, ErrInvalidUserInput
	}
	if err := validatePasswordAssignment(newPassword, os.Getenv); err != nil {
		return User{}, err
	}
	idx := -1
	var cur User
	for i, u := range m.users {
		if u.ID == userID {
			idx, cur = i, u
			break
		}
	}
	if idx < 0 {
		return User{}, ErrNotFound
	}
	if !CheckPassword(cur.PasswordHash, currentPassword) {
		return User{}, ErrCurrentPassword
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return User{}, err
	}
	cur.PasswordHash = hash
	cur.PasswordChangedAt = now.UTC()
	cur.UpdatedAt = now
	m.users[idx] = cur
	_ = m.RevokeSessionsAndAPIKeysForUser(ctx, userID)
	return cur, nil
}

func (m *memoryRepo) UpdateUser(ctx context.Context, id int64, patch UserPatch, actorID int64) (User, error) {
	idx := -1
	var cur User
	for i, u := range m.users {
		if u.ID == id {
			idx, cur = i, u
			break
		}
	}
	if idx < 0 || cur.Trial != nil {
		return User{}, ErrNotFound
	}
	next := cur
	if patch.DisplayName != nil {
		name := strings.TrimSpace(*patch.DisplayName)
		if name == "" || len([]rune(name)) > 80 {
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
		next.PasswordHash = hash
		next.PasswordChangedAt = time.Now().UTC()
	}
	if patch.FirebaseUIDPresent {
		if patch.FirebaseUID != nil {
			uid := strings.TrimSpace(*patch.FirebaseUID)
			if uid == "" || len(uid) > 128 {
				return User{}, ErrInvalidUserInput
			}
			for _, u := range m.users {
				if u.ID != id && u.FirebaseUID != nil && *u.FirebaseUID == uid {
					return User{}, ErrInvalidUserInput
				}
			}
			next.FirebaseUID = &uid
		} else {
			next.FirebaseUID = nil
		}
	}
	if err := validateUserMutation(ctx, m, cur, next, actorID); err != nil {
		return User{}, err
	}
	next.UpdatedAt = time.Now().UTC()
	m.users[idx] = next
	if (next.Disabled && !cur.Disabled) || patch.Password != nil {
		_ = m.RevokeSessionsAndAPIKeysForUser(ctx, id)
	}
	return next, nil
}

func (m *memoryRepo) CountEnabledAdmins(context.Context) (int64, error) {
	var n int64
	for _, u := range m.users {
		if u.Role == RoleAdmin && !u.Disabled {
			n++
		}
	}
	return n, nil
}

func (m *memoryRepo) putSession(s Session) {
	if m.sessions == nil {
		m.sessions = map[string]Session{}
	}
	m.sessions[sessionIDHash(s.ID)] = s
}

func (m *memoryRepo) CreateSession(_ context.Context, userID int64, now time.Time) (Session, error) {
	if m.createSessionFail != nil {
		return Session{}, m.createSessionFail
	}
	id, err := newSessionID()
	if err != nil {
		return Session{}, err
	}
	s := Session{ID: id, UserID: userID, ExpiresAt: now.Add(SessionTTL), CreatedAt: now}
	m.putSession(s)
	return s, nil
}

func (m *memoryRepo) DeleteSession(_ context.Context, id string) error {
	delete(m.sessions, sessionIDHash(id))
	return nil
}

func (m *memoryRepo) DeleteSessionsForUser(_ context.Context, userID int64) error {
	for id, s := range m.sessions {
		if s.UserID == userID {
			delete(m.sessions, id)
		}
	}
	return nil
}

// RevokeSessionsAndAPIKeysForUser mirrors the MySQL repository: sessions are deleted and active keys get revoked_at;
// the time differs (UTC_TIMESTAMP(3) there), so tests must not assert the value.
func (m *memoryRepo) RevokeSessionsAndAPIKeysForUser(ctx context.Context, userID int64) error {
	_ = m.DeleteSessionsForUser(ctx, userID)
	now := time.Now().UTC()
	for id, k := range m.apiKeys {
		if k.UserID == userID && k.RevokedAt == nil {
			k.RevokedAt = &now
			m.apiKeys[id] = k
		}
	}
	return nil
}

func (m *memoryRepo) PurgeExpiredSessions(_ context.Context, now time.Time) (int64, error) {
	var n int64
	for id, s := range m.sessions {
		if sessionExpired(s.ExpiresAt, now) {
			delete(m.sessions, id)
			n++
		}
	}
	return n, nil
}

func (m *memoryRepo) UserBySessionID(_ context.Context, sessionID string, now time.Time) (User, error) {
	s, ok := m.sessions[sessionIDHash(sessionID)]
	if !ok || sessionExpired(s.ExpiresAt, now) {
		return User{}, ErrUnauthorized
	}
	for _, u := range m.users {
		if u.ID == s.UserID {
			if u.Disabled || (u.Trial != nil && u.Trial.ended(now)) {
				return User{}, ErrUnauthorized
			}
			return m.withProjectAccess(u), nil
		}
	}
	return User{}, ErrUnauthorized
}

func (m *memoryRepo) CreateAPIKey(_ context.Context, userID int64, name string) (APIKeyCreated, error) {
	return m.createAPIKey(userID, 0, name)
}
func (m *memoryRepo) CreateProjectAPIKey(ctx context.Context, userID, projectID int64, name string) (APIKeyCreated, error) {
	if projectID <= 0 {
		return APIKeyCreated{}, ErrInvalidUserInput
	}
	if !m.usableProject(ctx, projectID) {
		return APIKeyCreated{}, ErrNotFound
	}
	return m.createAPIKey(userID, projectID, name)
}

// makeAPIKeyRoom is lockAPIKeyRoom and pruneRevokedAPIKeys.
func (m *memoryRepo) makeAPIKeyRoom(userID int64) error {
	role := ""
	for _, u := range m.users {
		if u.ID == userID {
			role = u.Role
			break
		}
	}
	if role == "" {
		return ErrNotFound
	}
	active := 0
	var revoked []APIKey
	for _, k := range m.apiKeys {
		switch {
		case k.UserID != userID:
		case k.RevokedAt == nil:
			active++
		default:
			revoked = append(revoked, k)
		}
	}
	if err := checkAPIKeyRoom(role, active); err != nil {
		return err
	}
	slices.SortFunc(revoked, func(a, b APIKey) int {
		return cmp.Or(b.RevokedAt.Compare(*a.RevokedAt), cmp.Compare(b.ID, a.ID))
	})
	for _, k := range revoked[min(len(revoked), keptRevokedAPIKeys):] {
		delete(m.apiKeys, k.ID)
	}
	return nil
}

func (m *memoryRepo) createAPIKey(userID, projectID int64, name string) (APIKeyCreated, error) {
	name = strings.TrimSpace(name)
	if err := validateAPIKeyName(name); err != nil {
		return APIKeyCreated{}, err
	}
	if err := m.makeAPIKeyRoom(userID); err != nil {
		return APIKeyCreated{}, err
	}
	plaintext, prefix, err := generateAPIKeyPlaintext(projectID)
	if err != nil {
		return APIKeyCreated{}, err
	}
	if m.apiKeys == nil {
		m.apiKeys = map[int64]APIKey{}
	}
	if m.nextAPIKeyID == 0 {
		m.nextAPIKeyID = 1
	}
	id := m.nextAPIKeyID
	m.nextAPIKeyID++
	now := time.Now().UTC()
	m.apiKeys[id] = APIKey{
		ID: id, UserID: userID, ProjectID: projectID, Name: name, KeyPrefix: prefix,
		KeyHash: hashAPIKeyPlaintext(plaintext), CreatedAt: now,
	}
	return APIKeyCreated{ID: id, ProjectID: projectID, Name: name, KeyPrefix: prefix, APIKey: plaintext, CreatedAt: now}, nil
}

func (m *memoryRepo) ListAPIKeys(_ context.Context, userID int64) ([]APIKey, error) {
	var out []APIKey
	for _, k := range m.apiKeys {
		if k.UserID == userID && k.RevokedAt == nil {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b APIKey) int {
		if a.ID > b.ID {
			return -1
		}
		if a.ID < b.ID {
			return 1
		}
		return 0
	})
	return out, nil
}

func (m *memoryRepo) RevokeAPIKey(_ context.Context, userID, keyID int64) error {
	k, ok := m.apiKeys[keyID]
	if !ok || k.UserID != userID || k.RevokedAt != nil {
		return ErrNotFound
	}
	now := time.Now().UTC()
	k.RevokedAt = &now
	m.apiKeys[keyID] = k
	return nil
}

func (m *memoryRepo) UserByAPIKeyHash(_ context.Context, keyHash string) (User, APIKey, error) {
	for _, k := range m.apiKeys {
		if k.KeyHash != keyHash || k.RevokedAt != nil || (k.ProjectID != 0 && !m.validProject(k.ProjectID)) {
			continue
		}
		for _, u := range m.users {
			if u.ID == k.UserID {
				u = m.withProjectAccess(u)
				if k.ProjectID != 0 && !u.canAccessProject(k.ProjectID) {
					return User{}, APIKey{}, ErrUnauthorized
				}
				return u, k, nil
			}
		}
		return User{}, APIKey{}, ErrUnauthorized
	}
	return User{}, APIKey{}, ErrUnauthorized
}

func (m *memoryRepo) TouchAPIKeyLastUsed(_ context.Context, keyID int64, now time.Time) error {
	k, ok := m.apiKeys[keyID]
	if !ok || k.RevokedAt != nil {
		return nil
	}
	t := now.UTC()
	k.LastUsedAt = &t
	m.apiKeys[keyID] = k
	return nil
}

func (m *memoryRepo) ListRelatedPeersForView(_ context.Context, keys []RelatedPeerKey) (map[RelatedPeerKey]Item, error) {
	out := make(map[RelatedPeerKey]Item)
	if len(keys) == 0 {
		return out, nil
	}
	want := make(map[RelatedPeerKey]struct{}, len(keys))
	for _, k := range keys {
		want[k] = struct{}{}
	}
	for _, card := range m.cards {
		key := RelatedPeerKey{ProjectID: m.cardProjectID(card), Number: card.Number}
		if _, ok := want[key]; !ok {
			continue
		}
		out[key] = Item{
			ID: card.ID, Number: card.Number, ProjectID: key.ProjectID,
			ViewAccess: card.ViewAccess, EditAccess: card.EditAccess, CreatedByUserID: card.CreatedByUserID,
			Title: card.Title, DeletedAt: card.DeletedAt,
		}
	}
	return out, nil
}

func (m *memoryRepo) ListACLEntriesForItems(_ context.Context, itemIDs []int64) (map[int64]ItemACL, error) {
	m.aclListCalls.Add(1)
	if m.aclListFail != nil {
		return nil, m.aclListFail
	}
	out := make(map[int64]ItemACL, len(itemIDs))
	if m.aclEntries == nil {
		return out, nil
	}
	for _, id := range itemIDs {
		if acl, ok := m.aclEntries[id]; ok {
			cp := ItemACL{
				ViewUserIDs: append([]int64(nil), acl.ViewUserIDs...),
				EditUserIDs: append([]int64(nil), acl.EditUserIDs...),
			}
			out[id] = cp
		}
	}
	return out, nil
}

func (m *memoryRepo) ReplaceItemACL(_ context.Context, id int64, viewAccess, editAccess string, viewIDs, editIDs []int64) (Item, error) {
	if err := ValidateViewAccess(viewAccess); err != nil {
		return Item{}, ErrInvalidACL
	}
	if err := ValidateEditAccess(editAccess); err != nil {
		return Item{}, ErrInvalidACL
	}
	c, ok := m.cards[id]
	if !ok || !m.living(c) {
		return Item{}, ErrNotFound
	}
	viewIDs = dedupeIDs(viewIDs)
	editIDs = dedupeIDs(editIDs)
	viewSet := map[int64]struct{}{}
	for _, uid := range viewIDs {
		viewSet[uid] = struct{}{}
	}
	for _, uid := range editIDs {
		if _, ok := viewSet[uid]; !ok {
			viewIDs = append(viewIDs, uid)
		}
	}
	c.ViewAccess = viewAccess
	c.EditAccess = editAccess
	m.cards[id] = c
	if m.aclEntries == nil {
		m.aclEntries = map[int64]ItemACL{}
	}
	m.aclEntries[id] = ItemACL{ViewUserIDs: viewIDs, EditUserIDs: editIDs}
	c.ACL = &ItemACL{ViewUserIDs: append([]int64(nil), viewIDs...), EditUserIDs: append([]int64(nil), editIDs...)}
	return c, nil
}

func (m *memoryRepo) InsertSecurityAuditEvent(_ context.Context, event SecurityAuditEvent) error {
	if m.nextSecurityAuditID == 0 {
		m.nextSecurityAuditID = 1
	}
	id := m.nextSecurityAuditID
	m.nextSecurityAuditID++
	cp := event
	cp.ID = id
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	detail := cp.Detail
	if len(detail) == 0 {
		detail = json.RawMessage(`{}`)
	}
	cp.Detail = slices.Clone(detail)
	m.enrichSecurityAuditLoginNames(&cp)
	m.securityAuditEvents = append(m.securityAuditEvents, cp)
	return nil
}

func (m *memoryRepo) ListSecurityAuditEvents(_ context.Context, limit int) ([]SecurityAuditEvent, error) {
	if m.listSecurityAuditFail != nil {
		return nil, m.listSecurityAuditFail
	}
	if limit < 1 {
		limit = defaultSecurityAuditListLimit
	}
	if limit > maxSecurityAuditListLimit {
		limit = maxSecurityAuditListLimit
	}
	n := len(m.securityAuditEvents)
	if n == 0 {
		return []SecurityAuditEvent{}, nil
	}
	start := n - limit
	if start < 0 {
		start = 0
	}
	out := make([]SecurityAuditEvent, 0, n-start)
	for i := n - 1; i >= start; i-- {
		ev := m.securityAuditEvents[i]
		m.enrichSecurityAuditLoginNames(&ev)
		out = append(out, ev)
	}
	return out, nil
}

func (m *memoryRepo) enrichSecurityAuditLoginNames(ev *SecurityAuditEvent) {
	if ev.ActorLoginName != "" && ev.TargetLoginName != "" {
		return
	}
	for _, u := range m.users {
		if ev.ActorLoginName == "" && u.ID == ev.ActorUserID {
			ev.ActorLoginName = u.LoginName
		}
		if ev.TargetLoginName == "" && u.ID == ev.TargetUserID {
			ev.TargetLoginName = u.LoginName
		}
	}
}

func (m *memoryRepo) GoogleLinked(ctx context.Context, id int64) (bool, error) {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	if u, err := m.GetUser(ctx, id); err != nil || u.Disabled {
		return false, ErrNotFound
	}
	_, linked := m.googleSubjects[id]
	return linked, nil
}
func (m *memoryRepo) LinkGoogle(ctx context.Context, id int64, subject string) error {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	if u, err := m.GetUser(ctx, id); err != nil || u.Disabled || !validGoogleSubject(subject) {
		return ErrNotFound
	}
	for owner, sub := range m.googleSubjects {
		if owner == id || sub == subject {
			return ErrGoogleLinkConflict
		}
	}
	if m.googleSubjects == nil {
		m.googleSubjects = make(map[int64]string)
	}
	m.googleSubjects[id] = subject
	return nil
}
func (m *memoryRepo) UserByGoogleSubject(ctx context.Context, subject string) (User, error) {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	for id, sub := range m.googleSubjects {
		if sub == subject {
			if u, err := m.GetUser(ctx, id); err == nil && !u.Disabled {
				return u, nil
			}
		}
	}
	return User{}, ErrNotFound
}

func (m *memoryRepo) GitHubLinked(ctx context.Context, id int64) (bool, error) {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	if u, err := m.GetUser(ctx, id); err != nil || u.Disabled {
		return false, ErrNotFound
	}
	_, linked := m.githubIDs[id]
	return linked, nil
}
func (m *memoryRepo) LinkGitHub(ctx context.Context, id, githubID int64) error {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	if u, err := m.GetUser(ctx, id); err != nil || u.Disabled || githubID <= 0 {
		return ErrNotFound
	}
	for owner, linked := range m.githubIDs {
		if owner == id || linked == githubID {
			return errOAuthLinkConflict
		}
	}
	if m.githubIDs == nil {
		m.githubIDs = make(map[int64]int64)
	}
	m.githubIDs[id] = githubID
	return nil
}
func (m *memoryRepo) UserByGitHubID(ctx context.Context, githubID int64) (User, error) {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	for id, linked := range m.githubIDs {
		if linked == githubID {
			if u, err := m.GetUser(ctx, id); err == nil && !u.Disabled {
				return u, nil
			}
		}
	}
	return User{}, ErrNotFound
}

type oauthAccountKey struct {
	provider string
	userID   int64
}

func (m *memoryRepo) OAuthLinked(ctx context.Context, provider string, id int64) (bool, error) {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	if u, err := m.GetUser(ctx, id); err != nil || u.Disabled {
		return false, ErrNotFound
	}
	_, linked := m.oauthSubjects[oauthAccountKey{provider, id}]
	return linked, nil
}
func (m *memoryRepo) LinkOAuth(ctx context.Context, provider string, id int64, subject string) error {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	if u, err := m.GetUser(ctx, id); err != nil || u.Disabled || !validOAuthSubject(subject) {
		return ErrNotFound
	}
	for owner, linked := range m.oauthSubjects {
		if owner.provider == provider && (owner.userID == id || linked == subject) {
			return errOAuthLinkConflict
		}
	}
	if m.oauthSubjects == nil {
		m.oauthSubjects = make(map[oauthAccountKey]string)
	}
	m.oauthSubjects[oauthAccountKey{provider, id}] = subject
	return nil
}
func (m *memoryRepo) UserByOAuthSubject(ctx context.Context, provider, subject string) (User, error) {
	m.accountLinkMu.Lock()
	defer m.accountLinkMu.Unlock()
	for owner, linked := range m.oauthSubjects {
		if owner.provider == provider && linked == subject {
			if u, err := m.GetUser(ctx, owner.userID); err == nil && !u.Disabled {
				return u, nil
			}
		}
	}
	return User{}, ErrNotFound
}
