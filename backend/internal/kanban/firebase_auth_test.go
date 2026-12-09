package kanban

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
)

type mockFirebaseVerifier struct {
	claims FirebaseTokenClaims
	err    error
	calls  int
}

func (m *mockFirebaseVerifier) VerifyIDToken(context.Context, string) (FirebaseTokenClaims, error) {
	m.calls++
	if m.err != nil {
		return FirebaseTokenClaims{}, m.err
	}
	return m.claims, nil
}

func TestFirebaseLoginSuccess(t *testing.T) {
	repo := fresh()
	uid := "firebase-uid-1"
	repo.users[0].FirebaseUID = &uid
	mock := &mockFirebaseVerifier{claims: FirebaseTokenClaims{UID: uid, Email: "admin@example.com"}}
	h := NewHandler(repo, WithFirebaseTokenVerifier(mock))
	w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"good-token"}`)
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	var pub UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if pub.LoginName != "admin" {
		t.Fatalf("got %+v", pub)
	}
	found := false
	for _, c := range w.Result().Cookies() {
		if c.Name == SessionCookieName && c.Value != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing sb_session cookie")
	}
	if mock.calls != 1 {
		t.Fatalf("verify calls=%d", mock.calls)
	}
}

func TestFirebaseLoginUnlinked401(t *testing.T) {
	repo := fresh()
	mock := &mockFirebaseVerifier{claims: FirebaseTokenClaims{UID: "unknown-uid", Email: "x@example.com"}}
	h := NewHandler(repo, WithFirebaseTokenVerifier(mock))
	w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"tok"}`)
	if w.Code != 401 {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestFirebaseLoginNotConfigured503(t *testing.T) {
	h := NewHandler(fresh())
	w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"tok"}`)
	if w.Code != 503 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
}

func TestFirebaseLoginOriginRejected(t *testing.T) {
	repo := fresh()
	uid := "firebase-uid-1"
	repo.users[0].FirebaseUID = &uid
	mock := &mockFirebaseVerifier{claims: FirebaseTokenClaims{UID: uid, Email: "a@b.c"}}
	h := NewHandler(repo, WithPublicOrigin(testPublicOrigin), WithFirebaseTokenVerifier(mock))
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/auth/firebase", strings.NewReader(`{"idToken":"tok"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin=%d body=%s", w.Code, w.Body)
	}
}

func TestFirebaseRateLimitSeparateFromLogin(t *testing.T) {
	repo := fresh()
	uid := "firebase-uid-1"
	repo.users[0].FirebaseUID = &uid
	mock := &mockFirebaseVerifier{err: errFirebaseTokenInvalid}
	h := NewHandler(repo, WithFirebaseTokenVerifier(mock))
	for i := 0; i < loginFailureLimit; i++ {
		if w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"bad"}`); w.Code != 401 {
			t.Fatalf("fail %d: %d", i+1, w.Code)
		}
	}
	if w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"bad"}`); w.Code != 429 {
		t.Fatalf("locked firebase want 429 got %d", w.Code)
	}
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 200 {
		t.Fatalf("login must stay unlocked: %d %s", w.Code, w.Body)
	}
}

func TestPatchUserFirebaseUID(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	w := request(h, "PATCH", "/api/users/1", `{"firebaseUid":"uid-abc"}`)
	if w.Code != 200 {
		t.Fatalf("set=%d %s", w.Code, w.Body)
	}
	u, err := repo.GetUser(t.Context(), 1)
	if err != nil || u.FirebaseUID == nil || *u.FirebaseUID != "uid-abc" {
		t.Fatalf("got %#v err=%v", u.FirebaseUID, err)
	}
	w = request(h, "PATCH", "/api/users/1", `{"firebaseUid":null}`)
	if w.Code != 200 {
		t.Fatalf("clear=%d", w.Code)
	}
	u, err = repo.GetUser(t.Context(), 1)
	if err != nil || u.FirebaseUID != nil {
		t.Fatalf("cleared %#v err=%v", u.FirebaseUID, err)
	}
}

func TestPublicConfigFirebaseBlock(t *testing.T) {
	h := NewHandler(fresh())
	w := request(h, "GET", "/api/public-config", "")
	var bare map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &bare); err != nil {
		t.Fatal(err)
	}
	if _, ok := bare["firebase"]; ok {
		t.Fatal("firebase key must be omitted when unset")
	}
	h = NewHandler(fresh(), WithFirebasePublicConfig(&FirebasePublicConfig{
		APIKey: "AIza", AuthDomain: "x.firebaseapp.com", ProjectID: "proj",
	}))
	w = request(h, "GET", "/api/public-config", "")
	var body struct {
		Firebase *FirebasePublicConfig `json:"firebase"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Firebase == nil || body.Firebase.ProjectID != "proj" {
		t.Fatalf("got %#v", body.Firebase)
	}
	// Incomplete → omit
	h = NewHandler(fresh(), WithFirebasePublicConfig(&FirebasePublicConfig{APIKey: "only"}))
	w = request(h, "GET", "/api/public-config", "")
	bare = nil
	_ = json.Unmarshal(w.Body.Bytes(), &bare)
	if _, ok := bare["firebase"]; ok {
		t.Fatal("incomplete firebase must be omitted")
	}
}

func TestFirebaseDisabledUser401(t *testing.T) {
	repo := fresh()
	hash, _ := HashPassword("member-pass")
	uid := "mem-fb"
	repo.users = append(repo.users, User{
		ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash,
		Role: RoleMember, FirebaseUID: &uid, Disabled: true,
	})
	mock := &mockFirebaseVerifier{claims: FirebaseTokenClaims{UID: uid, Email: "m@e.com"}}
	h := NewHandler(repo, WithFirebaseTokenVerifier(mock))
	w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"tok"}`)
	if w.Code != 401 {
		t.Fatalf("disabled=%d", w.Code)
	}
}

func TestValidateFirebaseIDTokenClaims(t *testing.T) {
	const projectID = "my-project"
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	valid := firebaseIDTokenPayload{
		Aud:      projectID,
		Iss:      firebaseIssuerPrefix + projectID,
		Sub:      "uid-1",
		Iat:      now.Add(-time.Minute).Unix(),
		Exp:      now.Add(time.Hour).Unix(),
		AuthTime: now.Add(-2 * time.Minute).Unix(),
	}

	tests := []struct {
		name    string
		payload firebaseIDTokenPayload
		wantErr bool
	}{
		{name: "success", payload: valid, wantErr: false},
		{
			name: "iat within skew",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub,
				Iat: now.Add(2 * time.Minute).Unix(), Exp: valid.Exp, AuthTime: valid.AuthTime,
			},
			wantErr: false,
		},
		{
			name: "auth_time within skew",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub,
				Iat: valid.Iat, Exp: valid.Exp, AuthTime: now.Add(2 * time.Minute).Unix(),
			},
			wantErr: false,
		},
		{
			name: "wrong aud",
			payload: firebaseIDTokenPayload{
				Aud: "other", Iss: valid.Iss, Sub: valid.Sub, Iat: valid.Iat, Exp: valid.Exp, AuthTime: valid.AuthTime,
			},
			wantErr: true,
		},
		{
			name: "wrong iss",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: firebaseIssuerPrefix + "other", Sub: valid.Sub, Iat: valid.Iat, Exp: valid.Exp, AuthTime: valid.AuthTime,
			},
			wantErr: true,
		},
		{
			name: "expired exp",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub, Iat: valid.Iat, Exp: now.Unix(), AuthTime: valid.AuthTime,
			},
			wantErr: true,
		},
		{
			name: "empty sub",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: "", Iat: valid.Iat, Exp: valid.Exp, AuthTime: valid.AuthTime,
			},
			wantErr: true,
		},
		{
			name: "missing iat",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub, Iat: 0, Exp: valid.Exp, AuthTime: valid.AuthTime,
			},
			wantErr: true,
		},
		{
			name: "future iat beyond skew",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub,
				Iat: now.Add(firebaseTokenClockSkew + time.Minute).Unix(), Exp: valid.Exp, AuthTime: valid.AuthTime,
			},
			wantErr: true,
		},
		{
			name: "missing auth_time",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub, Iat: valid.Iat, Exp: valid.Exp, AuthTime: 0,
			},
			wantErr: true,
		},
		{
			name: "future auth_time beyond skew",
			payload: firebaseIDTokenPayload{
				Aud: valid.Aud, Iss: valid.Iss, Sub: valid.Sub, Iat: valid.Iat, Exp: valid.Exp,
				AuthTime: now.Add(firebaseTokenClockSkew + time.Minute).Unix(),
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateFirebaseIDTokenClaims(tt.payload, projectID, now)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestGoogleFirebaseVerifierRejectsBadSignature(t *testing.T) {
	const projectID = "my-project"
	const kid = "test-kid"
	trusted, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	forger, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	payload, err := json.Marshal(firebaseIDTokenPayload{
		Aud:      projectID,
		Iss:      firebaseIssuerPrefix + projectID,
		Sub:      "uid-forged",
		Iat:      now.Add(-time.Minute).Unix(),
		Exp:      now.Add(time.Hour).Unix(),
		AuthTime: now.Add(-2 * time.Minute).Unix(),
		Email:    "forged@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: forger}, &jose.SignerOptions{
		ExtraHeaders: map[jose.HeaderKey]interface{}{"kid": kid},
	})
	if err != nil {
		t.Fatal(err)
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := jws.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}

	v := &googleFirebaseVerifier{
		projectID: projectID,
		keys:      map[string]*rsa.PublicKey{kid: &trusted.PublicKey},
		fetchedAt: time.Now().UTC(),
	}
	_, err = v.VerifyIDToken(context.Background(), compact)
	if !errors.Is(err, errFirebaseTokenInvalid) {
		t.Fatalf("want errFirebaseTokenInvalid, got %v", err)
	}
}

func TestGoogleFirebaseVerifierAcceptsValidSignature(t *testing.T) {
	const projectID = "my-project"
	const kid = "good-kid"
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	payload, err := json.Marshal(firebaseIDTokenPayload{
		Aud:      projectID,
		Iss:      firebaseIssuerPrefix + projectID,
		Sub:      "uid-ok",
		Iat:      now.Add(-time.Minute).Unix(),
		Exp:      now.Add(time.Hour).Unix(),
		AuthTime: now.Add(-2 * time.Minute).Unix(),
		Email:    "ok@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, &jose.SignerOptions{
		ExtraHeaders: map[jose.HeaderKey]interface{}{"kid": kid},
	})
	if err != nil {
		t.Fatal(err)
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := jws.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}

	v := &googleFirebaseVerifier{
		projectID: projectID,
		keys:      map[string]*rsa.PublicKey{kid: &key.PublicKey},
		fetchedAt: time.Now().UTC(),
	}
	claims, err := v.VerifyIDToken(context.Background(), compact)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UID != "uid-ok" || claims.Email != "ok@example.com" {
		t.Fatalf("got %+v", claims)
	}
}

func TestPatchUserFirebaseUIDDuplicate400(t *testing.T) {
	repo := fresh()
	bob, err := repo.CreateUser(t.Context(), UserCreateInput{
		LoginName: "bob", Password: "password1", DisplayName: "Bob", Role: RoleMember,
	})
	if err != nil {
		t.Fatal(err)
	}
	uid := "shared-uid"
	h := NewHandler(repo)
	if w := request(h, "PATCH", "/api/users/1", `{"firebaseUid":"`+uid+`"}`); w.Code != 200 {
		t.Fatalf("admin set=%d %s", w.Code, w.Body)
	}
	w := request(h, "PATCH", "/api/users/"+strconv.FormatInt(bob.ID, 10), `{"firebaseUid":"`+uid+`"}`)
	if w.Code != 400 {
		t.Fatalf("duplicate want 400 got %d %s", w.Code, w.Body)
	}
}

func TestSecurityAuditFirebaseLoginSuccess(t *testing.T) {
	repo := fresh()
	uid := "firebase-uid-audit"
	repo.users[0].FirebaseUID = &uid
	mock := &mockFirebaseVerifier{claims: FirebaseTokenClaims{UID: uid, Email: "admin@example.com"}}
	buf := withAuditLog(t)
	h := NewHandler(repo, WithFirebaseTokenVerifier(mock))
	w := requestAnon(h, "POST", "/api/auth/firebase", `{"idToken":"good-token"}`)
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	out := buf.String()
	if countAuditEvent(out, "auth.login", "success") != 1 {
		t.Fatalf("want auth.login success: %s", out)
	}
	if !strings.Contains(out, `"auth_method":"firebase"`) {
		t.Fatalf("auth_method firebase: %s", out)
	}
}
