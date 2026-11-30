# プラン: js/mjs/css location の edge Basic 免除（#187）

設計: `docs/superpowers/specs/2026-11-30-card187-nginx-hashed-assets-no-basic-design.md`

## タスク

### 1. nginx.conf

- `location ~* ^/(?!api/).+\.(?:js|mjs|css)$` に `auth_basic off;`
- SPA XHR コメントの **/api/ 説明は残し**、edge Basic の対象を「HTML・`location /`。js|mjs|css location は off」と追記

### 2. check-nginx-cache.sh

- **`deploy/nginx.conf` のみ**: 当該 location ブロック内に `auth_basic off` があることを必須 assert（`frontend/nginx.conf` は対象外）
- `--selftest` 成功 fixture に `auth_basic off;` を入れ、欠落時に失敗する variant を追加
- deploy-guards が既に本スクリプトを呼ぶことを確認

### 3. SECURITY.md

- Production nginx Basic: HTML・`location /` は Basic；js/mjs/css 拡張子ブロックは off（本番 outputHashing 前提・nginx はハッシュ非判定）

### 4. 検証

```bash
bash scripts/check-nginx-cache.sh
bash scripts/check-nginx-cache.sh --selftest
bash scripts/check-nginx-tls-headers.sh
# deploy-guards が呼ぶ他 check-nginx-* も含め緑
```
