# 設計: js/mjs/css location の edge Basic 免除（#187）

## 問題

Cloud Run の nginx は server 既定で `auth_basic`（`.htpasswd` = bcrypt コスト 10）。`location /` と `location ~* …\.(js|mjs|css)$` の両方に継承される。ブラウザは同一 realm で `Authorization` を付け直すが、**nginx は結果を覚えずリクエストごとに bcrypt**する。初回表示で JS が数十本あるとワーカーが止まり、`/api/` 中継も遅れる。

## 方針（採用）

カード改善案の前者: **既存の `location ~* ^/(?!api/).+\.(?:js|mjs|css)$` に `auth_basic off`**。

- nginx はコンテンツハッシュの有無を見ない。免除単位は **拡張子ブロック全体**。本番 Angular ビルドは `outputHashing` 前提で、当該 location に載るファイルは実質フィンガープリント付きバンドルである（ハッシュ無し `.js` を `root` に置いた場合も同様に免除される——実装境界として受容）。
- クライアント向けバンドルにサーバ秘密は載せない（既存の前提。#105 の bcrypt 化は edge ゲート強化であり、バンドル秘匿が目的ではない）。
- `location /`（`index.html` と HTML フォールバック）は **edge Basic を維持**。初回ドキュメント取得で 1 回照合すれば足り、以降の js/mjs/css は認証なし。
- bcrypt コスト下げは採らない（#105 の強度を落とさない）。

## 完了条件

- 初回表示で bcrypt 回数が **静的ファイル本数に比例しない**（HTML 等の Basic 対象に限られる）。
- `/api/`・login・health は現状どおり `auth_basic off`。
- HTML 経路（`location /`）は Basic 必須のまま。

## 変更点

- `deploy/nginx.conf`:
  - 当該 js/mjs/css location に `auth_basic off;`
  - L75–76 付近コメントを「edge Basic は HTML／`location /`。js|mjs|css location は off」に更新
- `scripts/check-nginx-cache.sh`（または既存の同一 location を見る check）に「当該 location ブロック内に `auth_basic off`」を必須化し、`--selftest` と deploy-guards 経由で CI 固定（L-1051）
- `SECURITY.md`: UI edge Basic は HTML／`location /`；**拡張子ブロック**（js/mjs/css。本番は outputHashing 前提で nginx はハッシュを見ない）は免除

## 非目標

- nginx の Basic 結果キャッシュモジュール導入
- Compose 用 `frontend/nginx.conf`（edge Basic 無し）の変更
- MCP / アプリ Basic（#186）の変更

## リスクと受容

- 拡張子に一致する URL を知れば認証なしでバンドルを取得できる。内容はブラウザに配る公開フロントであり、デプロイごとにハッシュ付き URL が変わる運用。HTML 入口は Basic のまま。
- 古い `index.html` が古いハッシュを要求しても、既存どおり 404（HTML に落とさない）。

## 検証

- conf に対象 location の `auth_basic off` があることを check スクリプトで固定（deploy-guards）
- 既存 `check-nginx-tls-headers.sh` / deploy-guards が緑
- ガード追加時は他 check-nginx-* と同様、イメージ／curl の手動確認は任意だがスクリプト検査は必須
