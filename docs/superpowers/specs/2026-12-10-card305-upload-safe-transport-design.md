# 設計: #305 upload スクリプトの平文 HTTP 資格情報送信を止める

## 背景

`assertSafeBasicTransport`（`scripts/scrum-board-upload-auth.mjs`）はゲートウェイ Basic（`hasBasic`）があるときだけ https / loopback http を強制している（`if (!hasBasic) return`）。`upload-coverage-record.mjs` は常にログインパスワードと `sb_session` Cookie を送るため、Basic なしでも非 loopback の `http://` 外部ホストへ平文で資格情報が流れうる。loopback ホスト集合自体は既に `localhost` / `127.0.0.1` / `::1` / `[::1]` で `mcp/src/config.ts` と同型。本問題の本体は **検査が Basic ありのときしか走らないこと** である。

## 受け入れ条件

1. Basic 認証なしでも、非 loopback の `http://` に対してエラー終了する。
2. `https://` および loopback（`localhost` / `127.0.0.1` / `::1` / `[::1]`）の `http:` では通る。
3. 上記を単体テストで固定する。

## 決めたこと

- 修正箇所の正本は共有ヘルパ `scripts/scrum-board-upload-auth.mjs` の `assertSafeBasicTransport`（`upload-coverage-record.mjs` / `upload-perf-record.mjs` が利用）。
- ヘルパ内の `if (!hasBasic) return` を削除し、**常に** `baseUrl` が `https:` または loopback の `http:` であることを必須にする（ログイン＋Cookie を常に送るため）。
- 呼び出し側の `hasBasic` は `Authorization` 付与用のまま残す（transport 検査とは別）。
- loopback hostname: `localhost` / `127.0.0.1` / `::1` / `[::1]`（現状どおり / `mcp/src/config.ts` と同集合）。
- エラーメッセージは Basic 専用文言をやめ、資格情報送信全般向け（例: base URL must be https or loopback http）にする。
- 関数名は既存のまま（呼び出し差分を最小化）。挙動変更を設計・テストで明示する。
- 新規単体テスト: `scripts/scrum-board-upload-auth.test.mjs`（`node --test`）。`die` は throw するスタブで検証。

## 対象外

- MCP `loadConfig` の認証付き http 制限の変更（対照のみ）
- アップロード本体・API・CI ワークフローの変更
- `hasBasic` 引数の削除（シグネチャ互換のため残してよいが、transport 検査では無視する）
