# #292 ヘッダーにリポジトリ URL リンク

## 問題

ヘッダーのプロジェクト名（スイッチャー）の右に、そのプロジェクトのリモートリポジトリ（主に GitHub）へ飛ぶリンクが無い。ボード画面からリポジトリへ辿れない。

受け入れ:

- ヘッダーのプロジェクト名の少し右に、設定済みリポジトリ URL へのリンクを出す
- そのリンクから該当リモートへ移動できる

## 方針

1. **永続化**: `projects.repository_url`（TEXT NULL）。API では `repositoryUrl`（未設定は常に JSON `null`。キーは省略しない）。
2. **検証（BE/FE 共通規則）**: 空文字でクリア。非空は `https`・ホスト非空・userinfo 無し・長さ ≤ 2048。ホスト allowlist は設けない（GitHub 以外の Git ホストも可。「主に GitHub」は案内文言のみ）。
3. **権限**: `name` と同様、ログイン済みなら誰でも `PATCH` で更新可（`roadmap*` / `drawMyMapEmbedUrl` の制限は使わない）。
4. **応答に載せる場所**: `GET /api/projects` 一覧と `PATCH /api/projects/{id}` 応答の Project JSON。`GET /api/board/meta` は Project を返さないため対象外。ヘッダーは既存の `projectSession.projects()`（一覧取得）から active の URL を読む。
5. **ヘッダー UI**: `app-project-switcher` の直後（右隣）に、アクティブプロジェクトの `repositoryUrl` が非 null のときだけ `<a>` を出す。見た目は短いテキストリンク「リポジトリ」（アイコンのみにしない）。`target="_blank"` + `rel="noopener noreferrer"`。`aria-label` は「リポジトリを開く」。
6. **設定 UI**: `/projects` に入力欄。保存は既存 `patchProject`。空でクリア。

## 決めたこと

| 事項 | 決定 |
|------|------|
| ホスト制限 | 無し（https のみ） |
| 未設定 JSON | 常に `"repositoryUrl": null` |
| 未設定 UI | リンクを出さない |
| 編集者 | ログイン済み（name と同じ） |
| ヘッダー表示 | テキスト「リポジトリ」 |
| OpenAPI | Project スキーマと PATCH に追加 |

## 非ゴール

- PR 一覧や GitHub API 連携
- 複数リポジトリ
- サイドバー／ブランドロゴ側へのリンク
- board/meta への Project 追加

## 知見

- L-203: API・OpenAPI・FE 型・UI を同じ差分で揃える
- URL 検証は BE/FE 同じ規則
- update-api-doc で openapi.yaml を更新

## テスト方針

- BE: migrate、PATCH 検証（https/空/userinfo/過長）、一覧で `repositoryUrl` が null または文字列
- FE: 未設定でリンク無し、設定ありで `href`・`rel`・文言「リポジトリ」、projects 画面の保存
- OpenAPI 整合

## 完了条件

受け入れを満たし、上記検証が緑。
