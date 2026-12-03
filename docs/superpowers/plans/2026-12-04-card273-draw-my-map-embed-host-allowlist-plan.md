# #273 draw-my-map 埋め込みホスト allowlist — 実装プラン

**Goal:** 既知ホスト以外の embed URL を拒否し、CSP `frame-src` を同ホストに絞る。

**Architecture:** BE `project_embed.go` のホスト allowlist（既定 + `DRAW_MY_MAP_EMBED_HOSTS`）と FE `DRAW_MY_MAP_EMBED_HOSTS` 定数を揃える。CSP は 3 箇所を静的更新。OpenAPI 説明を追随。

**知見:** embed URL path/userinfo/sanitize（L 系）、CSP 退行防止（L-1039）、契約同期（L-974）。

## Task 1: BE allowlist

- [x] `defaultDrawMyMapEmbedHosts` = `draw-my-map.example`
- [x] `DRAW_MY_MAP_EMBED_HOSTS` パース（非空で丸ごと置換）と `normalizeEmbedHost`
- [x] `isAllowedDrawMyMapEmbedURL` でホスト検査
- [x] `sanitizeStoredDrawMyMapEmbedURL` を GET `/api/roadmap-embed` で維持（不合格→null）
- [x] テスト: PATCH 許可外ホスト → 400（`evil.example/share/hijack` 含む）
- [x] テスト: 既存規則回帰（http / path 外 /share/ / `?q=/share/` / `#/share/` / userinfo / 過長）
- [x] テスト: GET sanitize 許可外・不正 → `embedUrl=null`
- [x] テスト: env 置換・空復帰・ポート正規化（`TestDrawMyMapEmbedHostsEnv`）

## Task 2: FE + CSP

- [x] `DRAW_MY_MAP_EMBED_HOSTS` + `isAllowedDrawMyMapEmbedUrl` でホスト検査
- [x] 保存前検証 + GET 後 `sanitizeEmbedUrl`（不合格は表示しない）
- [x] エラー文言を許可ホスト前提に更新
- [x] `index.html` / `frontend/nginx.conf` / `deploy/nginx.conf` の `frame-src https://draw-my-map.example`
- [x] FE テスト: evil ホスト拒否（保存・表示）
- [x] 同一 PR チェックリスト: BE 有効ホストを変えるときは FE 定数 + CSP 3 ファイルを同じ差分で更新。複数ホスト時は `frame-src` に全オリジン列挙
- [x] CSP 変更後 `bash scripts/check-nginx-tls-headers.sh`（L-1039）

## Task 3: OpenAPI + 回帰スクリプト

- [x] `drawMyMapEmbedUrl` description を許可ホスト + env + CSP 固定に更新
- [x] `GET /api/roadmap-embed` に sanitize→null を明記
- [x] `python3 scripts/check-openapi-routes.py` → ok
- [x] `bash scripts/check-nginx-tls-headers.sh` → ok

## 検証

- `go test ./internal/kanban/ -count=1 -run 'Embed|DrawMyMap|ProjectPatchDrawMyMap'`
- FE: `roadmap` の `isAllowedDrawMyMapEmbedUrl` + 保存 UI + iframe 表示（sanitize）
- `python3 scripts/check-openapi-routes.py`
- `bash scripts/check-nginx-tls-headers.sh`
