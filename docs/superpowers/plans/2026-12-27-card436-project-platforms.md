# #436 プロジェクトの対象環境 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** プロジェクトに選んだ対象環境を、スマートフォンでも他の操作を隠さずヘッダーに表示する。

**Architecture:** 既存の Project と PATCH に platforms を追加する。ProjectSession を通して保存し、共通ヘッダーは選択中のデータを参照する。ヘッダーの実測高を既存の帯と共有する。

**Tech Stack:** Go、MySQL 8.4、Angular、Vitest、ブラウザーでの表示確認

**Spec:** [対象環境の設計](../specs/2026-12-27-card436-project-platforms-design.md)

## Global Constraints

候補は Web、Android、iOS、Windows、Mac の順で固定する。既存プロジェクトに値を推測して入れない。GitHub Actions は無効のままにする。以下は上から依存順で、各責務と対応するテストを同じコミットにする。

### 1. 候補の検証

- [ ] backend/internal/kanban/project_platforms_test.go で、空、全件の逆順、部分集合、重複、不明値、空文字を検査する。まず未定義で失敗することを確認する。
- [ ] 同階層の project_platforms.go に normalizeProjectPlatforms([]string) ([]string, bool) を加え、候補順の配列と成否を返す。空の結果も配列にする。backend で go test ./internal/kanban -run ProjectPlatforms を通す。

### 2. 保存と読み取り、API と権限

ProjectPatch の公開と権限チェックを同時に有効にするため、この節は1コミットにまとめる。

- [ ] project_platforms_integration_test.go と migrate_schema_readd_integration_test.go に MySQL の検証を追加する。新規・既存行の既定値、列の再作成と再実行、一覧への反映、別項目 PATCH での保持、空での解除を検証する。
- [ ] database/init/001_schema.sql と project_migrate.go に platforms VARCHAR(64) NOT NULL DEFAULT '' を加える。model.go の Project および project_patch.go の ProjectPatch に Platforms []string を追加する。nil の PATCH は省略、長さ 0 の非 nil は解除にする。ProjectPatch.Empty() の条件に p.Platforms == nil を加え、単独保存も解除も更新対象にする。
- [ ] project.go の scanProjectRow と列一覧を拡張し、空文字を空配列として復元する。PatchProject で正規化し、カンマ結合した値を更新する。省略時は SQL の COALESCE で保持する。テスト用 DB で該当する go test を通す。

- [ ] project_platforms_api_test.go で管理者・作成者の設定と解除、一般参加者の拒否、未所属の秘匿、不正値・型の 400、名前との複合更新拒否、null と省略、一覧・新規作成の空配列を検証する。
- [ ] project_handler.go の updateProject で platforms 指定時に requireProjectManager を通す。projectsFor で nil を空配列にする。handler_test.go のテスト用リポジトリも候補の検証・保持を本実装に合わせる。Go の対象テストと MySQL 込み全件、go vet ./...、go build ./... を通す。

### 3. クライアントの更新経路

- [ ] frontend/src/app/project-session.spec.ts で対象だけの送信、成功時の一覧反映、失敗時の維持、切替・更新中の拒否をテストする。
- [ ] models.ts で候補定数と ProjectPlatform 型、Project.platforms? を定義する。api-board.ts の patchProject と project-session.ts の setPlatforms(id: number, platforms: ProjectPlatform[]) を接続する。setRepositoryUrl と更新処理を共用し既存の排他制御とエラー経路を保つ。

### 4. 行ごとの編集

- [ ] projects.spec.ts で作成者・管理者の表示条件、既存値、複数行の独立、保存中、失敗と再試行、解除を確認する。
- [ ] projects.ts、projects.html、projects.css で canManage の行だけにラベル付きチェックボックス群と保存を加える。未保存の選択は行ごとに分離し成功時に破棄する。狭い幅では折り返す。frontend で npm test -- --watch=false --include src/app/projects.spec.ts --include src/app/project-session.spec.ts を通す。

### 5. ヘッダー

- [ ] app.spec.ts に未設定・旧形式、5件、切替と解除、読み上げ名の検証を追加する。ヘッダーの高さを測る箇所は ResizeObserver の通知と破棄を検証する。
- [ ] app.ts、app.html、app.css と styles.css で activeId に一致する projects の値を全列にわたる2行目に出す。未設定時は行ごと取り除く。狭幅の固定高 59px を外し、中央で環境名の間だけ折り返す。ヘッダーの最小高を CSS で定義し、実測した高さで --app-bar-height を更新する。320px で折り返した際も帯とチャットに重ならないことを確認する。
- [ ] npm test -- --watch=false と npm run build を通す。320px、375px、タブレット、PC で長い名前・5件・リポジトリ・件数・検索・メニューを同時表示する。横幅と位置を測り、ドロップダウン、帯、解除後の高さ、設定から反映までを操作確認する。最後に最新 main に rebase 後、./scripts/security-checks.sh を通す。
