# #273 draw-my-map 埋め込みホスト allowlist + CSP 縮小 — 設計

## 背景

埋め込み URL 検証は `https` と path に `/share/` があることだけで、ホスト allowlist が無い。FE は `bypassSecurityTrustResourceUrl`、nginx / meta CSP は `frame-src https:`。roadmapEdit 可能なメンバーが悪意ホストの `/share/` URL を設定すると、閲覧者の iframe にそのページを埋め込める。

## 決めたこと

1. **リポジトリ既定ホスト**: `draw-my-map.example` のみ。既存テスト・フィクスチャと一致。リポジトリ内の既定値はプレースホルダであり、本番で有効にしたいホストは **BE の `DRAW_MY_MAP_EMBED_HOSTS`**（とそれに揃えた FE 定数・CSP）で別途設定する。
2. **BE 有効リスト**: `DRAW_MY_MAP_EMBED_HOSTS`（カンマ区切りホスト名）が非空ならその一覧で**既定を丸ごと置換**（マージしない）。未設定・空・空白のみなら既定に戻す。ポート付きはホスト名のみ比較（`normalizeEmbedHost`）。
3. **FE**: 定数 `DRAW_MY_MAP_EMBED_HOSTS` はリポジトリ既定と同じ。実行時に BE env は読まない。本番ホストを変えるときは定数を同じ PR で更新する（追従対象＝「デプロイで使う有効リスト」）。
4. **CSP**: `frontend/src/index.html` meta・`frontend/nginx.conf`・`deploy/nginx.conf` の `frame-src` を `https://draw-my-map.example` に固定。複数ホストを許可するときは `frame-src https://a.example https://b.example` のように**全オリジンを列挙**する。`DRAW_MY_MAP_EMBED_HOSTS` は nginx/meta では読まれない。BE env を変えたら上記 3 静的ファイルを手更新する（自動同期しない）。
5. **既存規則は維持**: 空＝クリア、非空は https・User 無し・**URL Path** に `/share/`（query / fragment にだけ `/share/` がある場合は不合格）・長さ ≤2048。GET 応答は不合格なら `null` sanitize。
6. **拒否の責務**: PATCH は BE が許可ホスト外を 400 で拒否。FE は保存前検証で UI からも送れないようにする（defense in depth）。GET sanitize は DB に残った不正値を iframe に出さない。
7. **契約**: OpenAPI の `drawMyMapEmbedUrl` と `GET /api/roadmap-embed`（許可外・不正は `embedUrl=null`）の説明を許可ホスト前提に更新。`scripts/check-openapi-routes.py` を通す（L-974）。
8. **非ゴール**: 本番ホストの DNS 調査・自動発見、FE へのビルド時 env 注入、CSP の動的生成、SSO / 双方向同期。

## 受け入れ

- 許可ホスト以外の `https://…/share/…` は PATCH で拒否され、FE UI からも保存できず、表示もしない。
- 許可ホストの `/share/` URL は従来どおり保存・iframe 表示できる。
- CSP `frame-src` が許可ホスト（複数なら列挙）に絞られ、`https:` ワイルドカードではない。
- nginx CSP 変更後は `scripts/check-nginx-tls-headers.sh` が通る（L-1039 退行防止）。

## 知見

- embed URL 知見（path・userinfo・sanitize・OpenAPI 同期）: ホスト allowlist と CSP 縮小を同変更で文書化・契約更新する。
- L-974: OpenAPI 説明と実装を同 PR で揃え、`check-openapi-routes.py` を通す。
- L-1039: 静的 CSP を meta + 両 nginx で揃え、`check-nginx-tls-headers.sh` で退行を防ぐ。
