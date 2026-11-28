# 入口 Basic と同じパスワード拒否（#174）設計

## 背景

カード #174:

> セキュリティ[低] 管理者のパスワードを、あとから入口の Basic 認証と同じ値に変更できる
>
> 入口の Basic（nginx）とアプリ管理者のパスワードが同じになる拒否は、空 DB の初期シードとデプロイスクリプトだけ。`UpdateUser` のパスワード変更は空拒否と長さ検査はあるが、`AUTH_PASSWORD` との一致は見ない。
>
> **完了条件:** どの利用者のパスワードも、入口の Basic と同じ値には設定できない。

関連知見: [L-1001](https://github.com/poteto317/dev-flow-kit)（シード／デプロイでの分離は PR #84 等で済。**変更経路の穴**が本カード）。

## 決めたこと

`/feature` 推奨案を自動採用（2026-11-29）。feature-spec 第 1・2 周を反映。

### 方針（推奨）

**A. パスワード設定時に `AUTH_PASSWORD` との一致を拒否する**（採用）

- 共有ヘルパ `passwordEqualsEdgeBasic(password string, getenv func(string) string) bool`（非空時のバイト一致・Trim なし）。`adminSeedCreds` と CRUD の両方から使い、比較条件の二重定義を避ける
- CRUD: `rejectPasswordIfEqualsEdgeBasic(...) error` — 一致時 `ErrPasswordEqualsEdgeBasic`、否则 nil。**Create** は共有 `validateUserCreate` の長さ検査直後（MySQL/memory 共通）。**Update** は MySQL `user.go` と memory の長さ検査直後の両方
- シード拒否は従来どおり `ErrAuthSeed`（起動失敗）。CRUD だけ新 sentinel + HTTP 固定文（混ぜない）
- 本番 getenv 既定は `os.Getenv`。単体は引数注入または `t.Setenv`
- `AUTH_PASSWORD` 空: 拒否しない
- HTTP: `failUserWrite` に `ErrPasswordEqualsEdgeBasic` → **400** + `入口の Basic 認証と同じパスワードは使えません。`（L-017: 値を出さない）
- 全ロール・全利用者

**B. 入口 Basic の利用者名分離** — 不採用

### 文書

- `docs/openapi.yaml` の POST/PATCH `/api/users` の 400 説明に本拒否を追記
- `SECURITY.md` に「CRUD でも `AUTH_PASSWORD` 同値を拒否」を L-1001 補完として短く追記

### やらないこと

- 既存ハッシュが偶然一致している場合の強制変更
- `AUTH_USER` と loginName の一致拒否
- フロントのみの拒否
- デプロイスクリプトの再変更

### テスト（L-174）

- `AUTH_PASSWORD` は `MinPasswordLength` 以上にして `t.Setenv`（長さ検査で止まらない）
- Create / PATCH 同値 → `errors.Is(..., ErrPasswordEqualsEdgeBasic)` または HTTP 固定 message。ボディに平文パスワード無し
- 異値・`AUTH_PASSWORD` 空 → 成功
- シード既存テストは維持

### 知見

- L-1001（本カードは変更経路の穴）
- L-017（エラーに秘密を出さない）
- L-174（拒否が手前の別検査で偽陰性にならない入力を使う）

### 受け入れ

1. 利用者作成で `AUTH_PASSWORD` と同値は拒否
2. パスワード変更でも同様
3. 拒否応答に秘密の値は含まれない
4. OpenAPI / SECURITY が契約を表す
