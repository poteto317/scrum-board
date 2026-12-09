# Plan: #292 ヘッダーにリポジトリ URL リンク

設計: `docs/superpowers/specs/2026-12-09-card292-header-repo-link-design.md`

## Tasks

- [x] 1. BE migrate `projects.repository_url`（TEXT NULL）。`Project.RepositoryURL *string`（json:`repositoryUrl`、**omitempty 禁止**で常にキーあり・未設定は null）。`ProjectPatch` にポインタし **`Empty()` に含める**（単独 PATCH が 400 にならないように）。List/Get/Patch の SELECT/UPDATE。検証ヘルパー: 空クリア可、非空は https・Host 非空・User 無し・≤2048・ホスト allowlist 無し。
- [x] 2. `updateProject`: `repositoryUrl` は name 同様ログイン済みなら可（`requireAdmin` / `requireRoadmapEdit` を付けない）。不正は 400。OpenAPI: Project スキーマと PATCH properties に `repositoryUrl`（nullable, maxLength 2048）と description。
- [x] 3. FE: `Project` 型に `repositoryUrl: string | null`。共通検証関数。`/projects` に入力・保存（空でクリア）。
- [x] 4. ヘッダー: `app-project-switcher` の直後に、active の `repositoryUrl != null` のときだけ `<a href>リポジトリ</a>`。`target="_blank"` `rel="noopener noreferrer"` `aria-label="リポジトリを開く"`。データは `projectSession.projects()`。
- [x] 5. テスト: BE migrate・PATCH（空/https/userinfo/過長/一覧 null|文字列）・権限（非 admin でも更新可）。FE 未設定でリンク無し、設定時 href/rel/文言/aria-label、projects 保存。OpenAPI チェック。

## 知見

- L-203: API・OpenAPI・FE 型・UI を同じ差分で揃える
- update-api-doc: `docs/openapi.yaml` を更新
- L-1598 は本カード対象外（提案 auto-apply ではない）
