# カード #299 パフォーマンス計測結果の記録ページ（サイドメニュー）設計

## 背景

かんばん #299: サイドメニューに「パフォーマンスの計測結果を記録するページ」へのリンクを追加し、記録ページを新設する。記録は計測ツールから自動登録し、手動入力欄は作らない。データはプロジェクトごとに分離する。

既存の `/coverage`（テストカバレッジ、#268/#282/#288）とは別物。週次ルール「画面表示と API の速度計測」や #238 系の本番計測結果を残すための閲覧面を用意する。

## カードを閉じる条件

1. 左サイドメニューに「計測」があり、`/perf` へ遷移する（カバレッジと同列）。
2. `/perf` は現在のアクティブプロジェクトの計測記録だけを一覧する（プロジェクト切替で入れ替わる。URL に `/projects/:id` は設けない）。
3. 画面に手動登録フォームは無い。登録は `POST /api/perf-records`（スクリプト／CI）のみ。
4. 一覧は新しい順。ログイン済みでそのプロジェクトを閲覧できるユーザーが閲覧でき、同じ権限で削除できる（編集 API は作らない）。
5. OpenAPI・マイグレーション・テストがある。

## 決めたこと（推奨採用）

| 項目 | 決定 |
|---|---|
| メニュー名 | 「計測」 |
| URL | `/perf` |
| API パス | `/api/perf-records?projectId=`（coverage と同型。ネストしない） |
| 1 件の記録 | 計測ラン 1 回 = 1 行。複数エンドポイントは `samples` 配列 |
| 必須 | `label`（trim 後 1〜200 文字。空白のみは 400。例: `2026-12-09 prod board`）、`samples`（1〜100 件） |
| sample | `path`（trim 後 1〜500。空白のみ 400）、`medianMs`（**整数** ms、0〜600000）。任意（省略・null 可。送るなら型・範囲を満たす）: `method`（trim 後 1〜16。空文字は省略扱い）、`p95Ms` / `ttfbMs`（整数 ms、0〜600000）、`bytes` / `gzipBytes`（整数、0〜2^31-1） |
| 任意ランメタ | `note`（trim 後最大 500。空は null）、`source`（trim 後最大 100。例: `curl-bench` / `manual-script`） |
| サーバ付与 | `id`, `projectId`, `createdAt`, `createdByUserId`, `createdByName` |
| 一覧上限 | **GET の取得上限のみ 200**（`created_at DESC, id DESC`）。DB に古い行は残す。保存件数の自動削除はしない（#268 と同型） |
| 権限 | プロジェクト閲覧可のログインユーザーが list/create/delete（coverage と同型） |
| FE | 表示専用。追加フォーム無し。削除ボタンあり。一覧列: 記録日時・label・sample 件数・source・**note**・記録者・削除。samples は **行の展開のみ**（別ペイン選択はしない） |
| 登録手段 | `scripts/upload-perf-record.mjs`。**入力は `--file record.json`（POST 本文と同形の JSON）を必須**。CLI で samples をバラ渡ししない。認証は coverage アップロードと同型（ログイン Cookie。API キー対応は任意で足してよいが必須ではない）。CI ワークフローは今回作らない |

## API

- `GET /api/perf-records?projectId={id}` → `{ items: PerfRecord[] }`
- `POST /api/perf-records?projectId={id}` 本文 `{ label, samples, note?, source? }` → 201 + record
- `DELETE /api/perf-records/{id}?projectId={id}` → 204

存在しないプロジェクトは **404**（`failProject` 系）。COOKIE_ONLY ではない（スクリプトが Cookie ログインまたは API キーで POST する）。

`samples` は DB に `samples_json`（MySQL JSON）として保存。応答では常に配列（空は許可しない＝作成時 1 件以上）。

## データ

テーブル `perf_records`:

- `id`, `project_id` FK ON DELETE CASCADE
- `label` VARCHAR(200) NOT NULL
- `note` VARCHAR(500) NULL
- `source` VARCHAR(100) NULL
- `samples_json` JSON NOT NULL
- `created_by_user_id`, `created_at`
- INDEX `(project_id, created_at DESC, id DESC)`

マイグレーションは `InitializePerfRecords`（coverage と同型のロック付き）。

## UI

- `PerfPage`（Angular standalone、`authGuard`）。`<app-active-project-context />`。
- プロジェクト切替: `bindProjectSwitchReload` + 世代ガード（L-040）。
- 状態表示（L-002）: **loading**（「読み込み中…」） / **error**（再読み込み） / **ready かつ 0 件**（「計測記録はまだありません。」）を分離。loading 中の空配列を成功の空案内にしない。
- 一覧テーブル列: 記録日時・label・sample 件数・source・**note**・記録者・削除。
- samples 詳細: **行の展開のみ**（別ペインや行選択ハイライトは作らない）。展開内の表は path / medianMs / 任意列（method, p95Ms, ttfbMs, bytes, gzipBytes）。
- サイドバー: `app.html` にカバレッジの直後へ「計測」リンク。`app.routes.ts` lazy。`header-menu` の `resolvePageKind` に `/perf` → `'board'`。
- busy 中・切替中は削除不可（L-653）。

## 知見（手順 4）

- L-040: 切替 reload + mutate 世代 + endSwitch
- L-001 / L-044: 成功応答後だけ一覧更新。境界（空 samples・過長 label）で 400
- L-002: 空一覧は成功の空配列。loading / error / ready-empty を UI で分離
- L-901: list/create/delete とも同じプロジェクト閲覧判定
- L-934: クエリ名は `projectId`
- L-974 / L-968: OpenAPI に status・requestBody を実装と揃える
- L-1452: 本 API は Cookie 専用にしない（ツール登録のため）
- L-029: レコード本文に秘密フィールドは無い。**upload スクリプトはログインパスワード等をログ・argv エコーに出さない**（coverage upload 同型）
- L-653: 削除連打防止・切替中不可

## 範囲外（起票する）

- 推移グラフ・比較 UI
- GitHub Actions からの定期計測ワークフロー
- samples のページング／一覧から内訳を遅延取得する最適化

## テスト

- migrate / memory repo: プロジェクト分離、一覧順、上限 200、samples 境界
- handler: 認証・他プロジェクト・バリデーション
- FE: ルート登録・ナビ文言・フォーム非表示・一覧と samples 展開・プロジェクト切替で再取得
- OpenAPI routes checker
- upload スクリプト: 正常系とバリデーション（`--help`）
