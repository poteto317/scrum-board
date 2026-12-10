# 実装プラン: #305 upload 平文 HTTP 資格情報ガード

設計: `docs/superpowers/specs/2026-12-10-card305-upload-safe-transport-design.md`

## 知見

- L-1058 / #107・#281 系は「Basic があるときだけ」https/loopback を強制する型。本カードの upload は login+cookie を**常時**送るため、そのゲート（`if (!hasBasic) return`）を残すのは誤り。upload ヘルパでは常時検査へ一般化する。

## Task 1 — 失敗するテストを先に書く
- [ ] 新規 `scripts/scrum-board-upload-auth.test.mjs`（`node --test`）
- [ ] ケース（`die` は Error を throw するスタブ）:
  - `hasBasic=false` + `http://example.com` → die（メッセージに旧 Basic 専用文言 `SCRUM_BOARD_AUTH_*` / `--basic-*` を含まないこと）
  - `hasBasic=true` + `http://example.com` → die（同上）
  - `https://example.com`（Basic 有無どちらでも）→ 通る
  - loopback `http://127.0.0.1` / `http://localhost` / `http://[::1]`（および `URL` が `::1` を返す形）→ 通る
- [ ] 実装前は `hasBasic=false` の外部 http が通ってしまうことを赤で確認

## Task 2 — assertSafeBasicTransport を常時適用
- [ ] `scripts/scrum-board-upload-auth.mjs`: `if (!hasBasic) return;` を**削除**し、常に https / loopback http を検査（L-1058 の Basic ゲートを upload では一般化）
- [ ] loopback: `localhost` / `127.0.0.1` / `::1` / `[::1]`
- [ ] エラーメッセージを資格情報送信向けに更新（Basic 専用文言をやめる）
- [ ] `hasBasic` 引数はシグネチャ互換のため残す（transport 検査では未使用）

## Task 3 — 検証
- [ ] `node --test scripts/scrum-board-upload-auth.test.mjs`
- [ ] `node scripts/upload-coverage-record.mjs --help`（import 確認）

## 対象外
- MCP config、upload 本体ロジック、CI YAML
