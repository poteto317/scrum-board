# カード 172: 状態を変える API に Origin と Content-Type の検証を掛ける 実装プラン

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** GET・HEAD・OPTIONS 以外のすべての要求に Origin（と Sec-Fetch-Site）の検証をミドルウェアで掛け、`decode` で `application/json` を必須にする。

**Architecture:** `csrf_origin.go` に `withOriginGuard` を足し、`NewHandler` で `withSessionAuth` の外側に置く。`http_transport.go` の `decode` の先頭で既存の `requireJSONContentType` を呼ぶ。

**Tech Stack:** Go（`backend/internal/kanban`、`net/http`、`httptest`）

**設計書:** `docs/superpowers/specs/2026-11-28-card172-csrf-origin-content-type-design.md`

**気をつける知見:** L-974（拒否理由を OpenAPI に書く。共通の規則として冒頭に書く）、L-1150（Origin の比較の相手。本番は `PUBLIC_ORIGIN` 必須）、L-095（全ルートを共通のミドルウェアで守る）、L-213（前提を文書に書く）。

**検証コマンド:**

```sh
cd backend && gofmt -l internal/kanban/csrf_origin.go internal/kanban/csrf_origin_test.go internal/kanban/handler.go internal/kanban/http_transport.go
cd backend && go vet ./... && go test ./...
cd mcp && npm test
```

`gofmt -l` は Task 1 に着手する前にも実行し、既に出るファイル（`csrf_origin.go` は const の桁揃えで既に出る）は、触った行だけを手で整形するか、ファイル全体の整形を許容する。`mcp` のテストは HTTP クライアントのヘッダの確認のため（変更はしない）。

---

## ファイル構成

- 変更: `backend/internal/kanban/csrf_origin.go` — `withOriginGuard`・`stateChangingMethod`・`requestFromAllowedOrigin`
- 変更: `backend/internal/kanban/handler.go` — `NewHandler` の組み立て
- 変更: `backend/internal/kanban/http_transport.go` — `decode`
- 新規: `backend/internal/kanban/csrf_origin_test.go`
- 変更: Content-Type を付けずに JSON を送っている既存テスト（Task 3）
- 変更: `frontend/nginx.conf` — `/api/` への `Host` を `$http_host` に（Task 3.5）
- 変更: `docs/api.md`、`docs/openapi.yaml`、`SECURITY.md`

---

### Task 1: Origin の検証のミドルウェア

**Files:**
- Modify: `backend/internal/kanban/csrf_origin.go`
- Modify: `backend/internal/kanban/handler.go`（`secured := h.withSessionAuth(mux)` の行）
- Create: `backend/internal/kanban/csrf_origin_test.go`

- [x] **Step 1: テストを先に書く**

`csrf_origin_test.go`:

```go
package kanban

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
)

const testPublicOrigin = "https://board.example"

func originReq(method, path, body, origin, fetchSite string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if fetchSite != "" {
		r.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	return r
}

func TestRequestFromAllowedOrigin(t *testing.T) {
	h := handler{publicOrigin: testPublicOrigin}
	cases := []struct {
		name, origin, fetchSite string
		want                    bool
	}{
		{"same origin", testPublicOrigin, "same-origin", true},
		{"same origin case-insensitive", "HTTPS://BOARD.EXAMPLE", "", true},
		{"other origin", "https://evil.example", "cross-site", false},
		{"sibling subdomain", "https://x.board.example", "same-site", false},
		{"null origin", "null", "", false},
		{"no origin, cross-site", "", "cross-site", false},
		{"no origin, same-site", "", "same-site", false},
		{"no origin, same-origin", "", "same-origin", true},
		{"no origin, none", "", "none", true},
		{"no origin, no fetch metadata (curl/MCP/scheduler)", "", "", true},
	}
	unset := handler{} // PUBLIC_ORIGIN unset: compare with the request's own origin (Host)
	r0 := originReq("POST", "http://127.0.0.1:4200/api/items", "{}", "http://127.0.0.1:4200", "same-origin")
	if !unset.requestFromAllowedOrigin(r0) {
		t.Fatal("unset PUBLIC_ORIGIN must accept the request's own origin")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := originReq("POST", "/api/items", "{}", tc.origin, tc.fetchSite)
			if got := h.requestFromAllowedOrigin(r); got != tc.want {
				t.Fatalf("requestFromAllowedOrigin=%v want %v", got, tc.want)
			}
		})
	}
}

func TestOriginGuardMethods(t *testing.T) {
	h := NewHandler(fresh(), WithPublicOrigin(testPublicOrigin))
	for _, rt := range []struct{ m, path string }{{"POST", "/api/items"}, {"PUT", "/api/items/order"}, {"PATCH", "/api/items/1"}, {"DELETE", "/api/items/1"}} {
		m := rt.m
		r := originReq(m, rt.path, "{}", "https://evil.example", "cross-site")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), msgForbiddenOrigin) {
			t.Fatalf("%s from other origin=%d %s", m, w.Code, w.Body)
		}
	}
	r := originReq("GET", "/api/board", "", "https://evil.example", "cross-site")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("GET must not be origin-checked, got %d", w.Code)
	}
}

func TestOriginGuardBlocksCrossOriginStateChanges(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithPublicOrigin(testPublicOrigin))
	send := func(method, path, body, origin string) *httptest.ResponseRecorder {
		r := originReq(method, path, body, origin, "")
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	usersBefore := len(repo.users)
	body := `{"loginName":"csrf-user","password":"password1","displayName":"X","role":"member"}`
	if w := send("POST", "/api/users", body, "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin create user=%d %s", w.Code, w.Body)
	}
	if len(repo.users) != usersBefore {
		t.Fatal("user must not be created from another origin")
	}

	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "keep", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/items/" + strconv.FormatInt(item.ID, 10)
	if w := send("DELETE", path, "", "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin delete=%d %s", w.Code, w.Body)
	}
	if repo.cards[item.ID].DeletedAt != nil {
		t.Fatal("item must not be deleted from another origin")
	}

	if w := send("POST", "/api/auth/logout", "", "https://evil.example"); w.Code != 403 {
		t.Fatalf("cross-origin logout=%d", w.Code)
	}
	if w := request(h, "GET", "/api/auth/me", ""); w.Code != 200 {
		t.Fatalf("session must survive cross-origin logout, me=%d", w.Code)
	}

	if w := send("POST", "/api/users", body, testPublicOrigin); w.Code != 201 && w.Code != 200 {
		t.Fatalf("same-origin create user=%d %s", w.Code, w.Body)
	}
}

func TestOriginGuardBlocksCrossOriginAttachmentUpload(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo, WithPublicOrigin(testPublicOrigin), WithBlobStorage(NewMemoryBlobStorage()))
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "a", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("field", "description")
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Disposition", `form-data; name="file"; filename="x.pdf"`)
	hdr.Set("Content-Type", "application/pdf") // valid upload: without the guard it would be stored
	part, _ := mw.CreatePart(hdr)
	_, _ = part.Write(pdfBytes())
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/api/items/by-number/"+strconv.FormatInt(item.Number, 10)+"/attachments", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.Header.Set("Origin", "https://evil.example")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin upload=%d %s", w.Code, w.Body)
	}
	if len(repo.attachments) != 0 {
		t.Fatal("attachment must not be stored from another origin")
	}
}

func TestOriginGuardAllowsNonBrowserClients(t *testing.T) {
	h := NewHandler(fresh(), WithPublicOrigin(testPublicOrigin))
	// MCP / curl: Basic auth, JSON body, no Origin and no Sec-Fetch-Site.
	w := requestWithBasic(h, "POST", "/api/items", `{"columnId":1,"title":"via mcp","description":"d"}`, "admin", "test-password")
	if w.Code != 201 && w.Code != 200 {
		t.Fatalf("non-browser POST=%d %s", w.Code, w.Body)
	}
}
```

（`fresh()` の `ItemInput` の必須項目、`POST /api/users` と `POST /api/items` の成功時のステータス、`CreateFormFile` の part の Content-Type が添付の検証で弾かれないかは、実装時に既存のテスト（`attachment_handler_test.go` の `postAttachment`、`users_handler_test.go`）に合わせて直す。添付の検証で弾かれても、Origin の 403 はそれより先なので期待は変わらない。）

- [x] **Step 2: 失敗を確認する**

Run: `cd backend && go test ./internal/kanban -run 'TestRequestFromAllowedOrigin|TestOriginGuard' -count=1`
Expected: コンパイルエラー（`requestFromAllowedOrigin` が無い）。

- [x] **Step 3: 実装**

`csrf_origin.go` の末尾に追加:

```go
// withOriginGuard rejects state-changing requests from other origins before session auth (#172).
// Browsers send Origin on POST/PUT/PATCH/DELETE; non-browser clients (curl, MCP, Cloud Scheduler)
// send neither Origin nor Sec-Fetch-Site and are not CSRF targets, so they pass.
func (h handler) withOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stateChangingMethod(r.Method) && !h.requestFromAllowedOrigin(r) {
			reply(w, http.StatusForbidden, map[string]string{"message": msgForbiddenOrigin})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func stateChangingMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// requestFromAllowedOrigin: Origin present → must match (originAllowed); absent → reject only
// cross-site / same-site fetch metadata (sibling subdomains are rejected too).
func (h handler) requestFromAllowedOrigin(r *http.Request) bool {
	if strings.TrimSpace(r.Header.Get("Origin")) != "" {
		return h.originAllowed(r)
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))) {
	case "cross-site", "same-site":
		return false
	default:
		return true
	}
}
```

`handler.go`: `secured := h.withSessionAuth(mux)` を `secured := h.withOriginGuard(h.withSessionAuth(mux))` にする。

- [x] **Step 4: テストが通ることを確かめる**

Run: `cd backend && go test ./internal/kanban -run 'TestRequestFromAllowedOrigin|TestOriginGuard' -count=1 -v`
Expected: PASS

---

### Task 2: `decode` で `application/json` を必須にする

**Files:**
- Modify: `backend/internal/kanban/http_transport.go`（`func decode`）
- Modify: `backend/internal/kanban/csrf_origin_test.go`

- [x] **Step 1: テストを先に足す**

```go
func TestDecodeRequiresJSONContentType(t *testing.T) {
	h := NewHandler(fresh())
	post := func(ct string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/items", strings.NewReader(`{"columnId":1,"title":"t","description":"d"}`))
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, ct := range []string{"text/plain", "application/x-www-form-urlencoded", ""} {
		if w := post(ct); w.Code != http.StatusUnsupportedMediaType || !strings.Contains(w.Body.String(), msgUnsupportedContentType) {
			t.Fatalf("Content-Type %q=%d %s", ct, w.Code, w.Body)
		}
	}
	if w := post("application/json; charset=utf-8"); w.Code != 201 && w.Code != 200 {
		t.Fatalf("json with charset=%d %s", w.Code, w.Body)
	}
}

func TestBodylessDeleteNeedsNoContentType(t *testing.T) {
	repo := fresh()
	h := NewHandler(repo)
	item, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "x", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("DELETE", "/api/items/"+strconv.FormatInt(item.ID, 10), nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: HandlerTestSessionID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code >= 400 {
		t.Fatalf("bodyless DELETE without Content-Type=%d %s", w.Code, w.Body)
	}
}
```

Run: `cd backend && go test ./internal/kanban -run 'TestDecodeRequiresJSONContentType|TestBodylessDeleteNeedsNoContentType' -count=1`
Expected: `TestDecodeRequiresJSONContentType` が FAIL（`text/plain` が受け付けられる）、`TestBodylessDeleteNeedsNoContentType` は PASS。

- [x] **Step 2: 実装**

`decode` の先頭（`r.Body = http.MaxBytesReader(...)` の前）に:

```go
	if !requireJSONContentType(w, r) {
		return false
	}
```

- [x] **Step 3: テストが通ることを確かめる**

Run: `cd backend && go test ./internal/kanban -run 'TestDecodeRequiresJSONContentType|TestBodylessDeleteNeedsNoContentType' -count=1 -v`
Expected: PASS

---

### Task 3: 既存のテストを直す

**Files:**
- Modify: `httptest.NewRequest` で POST・PUT・PATCH を組み立て、Content-Type を付けていないテスト（設計レビューの時点で `ai_project_chat_post_test.go`・`ai_project_chat_conversation_test.go`・`ai_project_chat_handler_test.go`・`attachment_handler_test.go`・`auth_handler_test.go` などに 16 か所）

- [x] **Step 1: 全件を流して失敗を洗い出す**

プランレビューの時点では失敗は 0 件だった（上の 16 か所は列挙の目安で、実際には Content-Type を付けている）。失敗が無ければヘッダを足して回らない。

Run: `cd backend && go test ./internal/kanban -count=1 2>&1 | grep -E '^(--- FAIL|FAIL|ok)'`

- [x] **Step 2: 失敗ごとに原因を見て直す**

- JSON の本文を送るのに Content-Type が無い → `r.Header.Set("Content-Type", "application/json")` を足す。
- 415 を期待していたテスト（AI 系の `isJSONRequest` など）が 415 のままか確かめる。本文が `{code, message}` から変わっていないこと。
- エラーの順序を確かめているテスト（例: `TestArchiveAutoArchiveRejectsInvalidContentTypeAndOrigin`）は、条件を別々の要求で送っているので通るはず。もし同じ要求で 415 と 403 の両方の条件を満たしていて落ちる場合は、期待を「403 が先」に直す（設計書の「決めたこと」）。
- 添付（multipart）のテストが落ちる場合は、`decode` を通っていないことを確かめる（通っていれば設計の前提が崩れているので止めて報告する）。

- [x] **Step 3: 検証コマンドをすべて実行する**

---

### Task 3.5: ローカル Compose の `web` で Host のポートを残す

**Files:**
- Modify: `frontend/nginx.conf`（37 行の `proxy_set_header Host $host;`）

- [x] **Step 1: 変更**

`proxy_set_header Host $host;` を `proxy_set_header Host $http_host;` にする（`$host` はポートを落とすため、`PUBLIC_ORIGIN` 未設定のローカルで Origin `http://127.0.0.1:4200` と一致しない）。直前の行に理由のコメントを 1 行足す（`# Keep the port so the API can compare Origin with the request origin when PUBLIC_ORIGIN is unset (#172).`）。

- [x] **Step 2: 確かめる**

```sh
./scripts/check-nginx-gzip.sh && ./scripts/check-nginx-cache.sh
docker run --rm -v "$PWD/frontend/nginx.conf:/etc/nginx/conf.d/default.conf:ro" --add-host api:127.0.0.1 nginx:1.28-alpine nginx -t
```

Expected: どちらも ok（`proxy_pass` の上流名が解決できないエラーが出る場合は `--add-host` の名前を `frontend/nginx.conf` の上流名に合わせる）。Docker が使えなければ未確認と報告する。

### Task 4: 文書

**Files:**
- Modify: `docs/api.md`、`docs/openapi.yaml`（`info.description`）、`SECURITY.md`

- [x] **Step 1: 共通の規則を書く**

`docs/openapi.yaml` の `info.description` と `docs/api.md` の冒頭の共通事項の節（実装時に見出しを確かめる）に、次の 2 点を書く:

1. GET・HEAD・OPTIONS 以外は、`Origin` が `PUBLIC_ORIGIN`（未設定ならリクエストの origin）と一致しないと 403（`リクエスト元が不正です。`）。`Origin` が無く `Sec-Fetch-Site` が `cross-site` / `same-site` の場合も 403。`Origin` も `Sec-Fetch-Site` も無い要求（curl・MCP・定期ジョブ）は検証しない。この 403 は、各オペレーションに書いた「エラーの順序」より先に判定する。
2. JSON の本文を受け取る API は、`Content-Type: application/json` でないと 415。本文は `{message}`。AI 系の 4 か所（`POST /api/items/refined`、アイテムの ai-chat、プロジェクトの ai-chat、`PUT /api/ai/credits`）だけは `{code: "unsupported_media_type", message}`。

`ruby -ryaml -e 'YAML.load_file("docs/openapi.yaml")'` で読み込めることを確かめる。

- [x] **Step 2: `SECURITY.md`**

認証の表に行を足す:

`| CSRF | State-changing requests (not GET/HEAD/OPTIONS) must carry an \`Origin\` equal to \`PUBLIC_ORIGIN\` (or, when unset, the request's own origin); without \`Origin\`, \`Sec-Fetch-Site: cross-site\`/\`same-site\` is rejected and non-browser clients (no fetch metadata) pass. JSON bodies require \`Content-Type: application/json\`. SameSite=Lax cookies remain as a second layer (#172) |`

既知の制限の節に足す:

- 本番は `PUBLIC_ORIGIN` と一致する URL で開く必要がある。Cloud Run の別の形の URL（`*.asia-northeast1.run.app` と `*-an.a.run.app`）で開くと、すべての更新が 403（`リクエスト元が不正です。`）になる（ログインには以前から同じ制約がある）。
- ローカルの Compose（`PUBLIC_ORIGIN` 未設定）では、比較の相手が Host から組み立てた origin になる。127.0.0.1 だけで待ち受けて公開しないことが前提。

---

## 範囲外（設計書の「決めたこと」より）

- 各オペレーションの OpenAPI の `responses` への 403・415 の追加（共通の規則として冒頭に書く）。
- 別の形の URL で開いた利用者に出る 403 の文言の変更。
- ~~ログインと定期ジョブのハンドラ内の既存の検証の削除（二重の安全網として残す）。~~ 実装後の差分で削除に変更した。

---

## 実装後の差分（SRP リファクタリング・ローカルレビュー・PR レビュー）

上の Task 1 Step 3 のコード（`h.originAllowed(r)` の呼び出し）と「範囲外」の最後の項目は初版。最終形は次のとおり。

- `csrf_origin.go`: `requireAllowedOrigin` を削除し、Origin の判定を `withOriginGuard` の 1 か所にまとめた。`originAllowed(origin, r)` は空でない Origin を引数で受け取って照合するだけにした（「Origin が空なら許可」の分岐は外した）。
- `auth_handler.go`: `login` の `requireJSONContentType` と `requireAllowedOrigin` の呼び出しを外し、Content-Type は `decode` に任せた（`decode` の直前に置いていただけなので応答は同じ）。
- `scheduler_job_auth.go`: `requireJobRunnerAuth` の `requireAllowedOrigin` を外した。3 ルートは本文を読まず `decode` を通らないので、`requireJSONContentType` は残した。
- テストを追加: `TestLoginOriginAndContentTypeViaGuardAndDecode`、`TestJobRunnerOriginAndContentType`（auto-archive・recurring/run・trash/purge）、`TestStateChangingMethod`、`TestRequestFromAllowedOriginComparesHost`（`PUBLIC_ORIGIN` 未設定の拒否側）（別の origin、Host のポート違い）。`auth_handler_test.go` の `TestArchiveAutoArchiveRejectsInvalidContentTypeAndOrigin` は新しいジョブのテストに含まれるので削除した。
- Task 3（既存テストの修正）は、失敗が 0 件だったので変更なし。
- 文書: `docs/api.md`・`docs/openapi.yaml` に、定期ジョブの 3 ルートは本文が無くても `application/json` 必須という例外を書いた。`/api/auth/login` の説明の Origin の記述は共通の規則に任せた。
- PR レビューでテストを追加・整理: `PUBLIC_ORIGIN` を設定しているときは、Host と同じ Origin も拒否するケース（リクエスト自身の origin へ戻らない）。Host との比較のチェック（`PUBLIC_ORIGIN` 未設定の許可・拒否と、設定時の優先）は `TestRequestFromAllowedOrigin` から `TestRequestFromAllowedOriginComparesHost` に分けた。成功の判定は既存のテストに合わせて `!= 201` にした。
