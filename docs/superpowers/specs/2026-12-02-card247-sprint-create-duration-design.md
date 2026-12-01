# スプリント作成の期間選択・終了日・期限なし週次作成（アイテム #247）

## 背景

既存のスプリント作成（`POST /api/sprints`・`/sprints` ダイアログ）は **名称・開始日・終了日がすべて必須**。`end_date` は `DATE NOT NULL`。期間の週数プリセットも、終了日なしのスプリントも、日曜ごとの自動作成も無い。

カード要件:

1. スプリント期間を **1〜4 週間**から選べる。
2. **終了日（いつまで）**を指定して作成できる。
3. 終了日未設定は **期限なし**とし、**毎週日曜日にそのスプリントを作成**する（繰り返し）。

関連: `docs/superpowers/specs/2026-11-21-sprint-design.md`、既存 `POST /api/recurring/run` のスケジューラ認証。

## 決めたこと（推奨案を採用）

AskUserQuestion は使わず、以下を採用する。

| 事項 | 採用 |
|------|------|
| 期間 1〜4 週 | **A** 作成 UI のプリセット。`endDate = startDate + (weeks×7 − 1 日)`（両端含む）。終了日フィールドは **計算結果を表示する読み取り専用**。手で変えたい場合は「カスタム」へ切替。API / DB に `durationWeeks` 列は持たない |
| 終了日指定 | **B** 「カスタム」で開始・終了とも必須（現状同等）。開始≤終了 |
| 期限なし＋週次 | **C** UI の「期限なし（毎週日曜に作成）」は **必ず** `weekly: true` かつ `endDate` 省略/`null`。サーバは週次ルールを有効化し、第 1 回の期限なし `planned` を作る。**`weekly` 無しの `endDate: null` は 400**（カード③と一致。ルール無しの単独期限なし作成は非目標） |
| 第 1 回開始日 | **D** 基準は **フォームの開始日 `base` のみ**（「作成日」とは書かない）。`base` が日曜ならその日、否则は次の日曜。生成スプリントは `startDate`＝その日、`endDate`＝null |
| 暦日・日曜判定 | **E** サーバもテストも **Asia/Tokyo の暦日**で日曜判定・日付を切る。UTC／サーバローカルは使わない |
| スケジューラ | **F** `POST /api/sprints/run-weekly`（既存 job token または admin）。Tokyo で今日が日曜でなければ 200 で no-op。日曜なら有効ルールごとに、`start_date=今日` かつ同一 `weekly_rule_id` の行が無ければ 1 本作る |
| 有効ルール数 | **G** プロジェクトあたり行は **最大 1**（無ければ INSERT、あれば UPDATE で name/goal を上書きし `enabled=1`）。**二行同時有効は作らない**（TX 内で project のルールを SELECT FOR UPDATE 相当で一本化）。`weekly: true` 再 POST は 409 にせず upsert |
| ルールの読み取り・無効化 | **H** `GET /api/sprint-weekly-rules?projectId=` で一覧（0〜1 件）。`PATCH /api/sprint-weekly-rules/{id}?projectId=` は `{enabled:false}` のみ本カード（他プロジェクト id は 404。L-934）。**削除 API は非目標**（無効化のみ） |
| PATCH スプリントの endDate | **I** 本カードの **対象外**。既存の必須終了日 PATCH 挙動は期限ありのまま。期限なし化やルール連動はしない |
| 既存行 | **J** `end_date` を NULL 可に緩めるだけ。既存行の値・id / createdAt は触らない（L-456） |
| バリデーション順 | **K** モード・日付検証をユーザー／DB より先（L-930） |
| 実装の分割 | **L** プランは少なくとも次の Task 群に分ける: (1) migrate + モデル (2) create/`weekly` + ルール GET/PATCH (3) `run-weekly` (4) 作成 UI (5) 一覧のルール表示・無効化 (6) OpenAPI |

残論点なし。

## 作成ダイアログ UX

- **期間**: select — `1週間` / `2週間` / `3週間` / `4週間` / `カスタム（終了日）` / `期限なし（毎週日曜に作成）`
- 1〜4 週: 開始日必須。終了日は計算表示で **readonly**
- カスタム: 開始・終了とも必須・編集可
- 期限なし: 開始日必須（第 1 回 `base`）。終了日入力は出さない。送信は `weekly: true`
- 名称必須。ゴールは作成時送らない（現状維持）

## データモデル

### `sprints`

- `end_date DATE NULL`
- `weekly_rule_id BIGINT NULL`（週次生成インスタンスの出典。手作成の期限ありは NULL）

### `sprint_weekly_rules`

| 列 | 型 | 備考 |
|----|-----|------|
| id | BIGINT PK AI | |
| project_id | BIGINT NOT NULL FK | |
| name | VARCHAR(120) NOT NULL | 生成スプリント名 |
| goal | TEXT NOT NULL | 既定 `''` |
| enabled | TINYINT(1) NOT NULL | 既定 1 |
| created_at / updated_at | DATETIME(3) | |

## API

| 操作 | 内容 |
|------|------|
| `POST /api/sprints` | 期限あり: `endDate` 必須。`weekly: true`: `endDate` は null/省略のみ。ルールを upsert（上記 G）＋第 1 回（その `startDate` が未作成なら）を 1 TX |
| `GET /api/sprints` / `GET …/{id}` | `endDate` は string または `null` |
| `GET /api/sprint-weekly-rules?projectId=` | `{ rules: [...] }`（通常 0〜1） |
| `PATCH /api/sprint-weekly-rules/{id}?projectId=` | `{enabled:false}`。成功前に UI を確定しない（L-001） |
| `POST /api/sprints/run-weekly` | スケジューラ。テストは Tokyo の日曜／非日曜を固定して件数を断言（実 Cloud Scheduler 配備は運用任せ。L-590） |

OpenAPI を実装に合わせて更新する。

## 受け入れ

1. 1〜4 週間を選ぶと終了日が readonly で `start + weeks×7 − 1` になり、作成するとその期間のスプリントができる（例: start=2026-01-05・2週 → end=2026-01-18）。
2. カスタムで終了日を指定して作成できる。
3. 「期限なし」でルールが有効・第 1 回は `endDate: null` かつ start は base が日曜なら base、否则次の日曜。Tokyo 日曜の `run-weekly` で追加 1 本、同日再実行で増えない。非日曜は増えない。`weekly: true` 再 POST はルール upsert（409 しない）。
4. ルール無効化に失敗したとき一覧の有効表示は変わらない（L-001）。
5. 期限あり既存の activate / complete / 表示は退行しない（L-062 の disabled＋再 GET を壊さない）。
6. 新 API は `projectId` クエリ（L-934）。他プロジェクトのルール id は 404。
7. `weekly` 無しで `endDate` null/省略は 400。

## 非目標

- ストーリーポイント、複数有効週次ルール、ルール削除 API、cron 自由編集、メンバー自動割当、ボードバッジ。
- PATCH でスプリントを期限なし化する操作。
- `weekly` 無しの単独 `endDate: null` 作成。
- 期限なしスプリントの自動 complete。
- Cloud Scheduler の本番ジョブ定義の追加（エンドポイントとテストまで）。

## 知見

- L-930 / L-001 / L-062 / L-456 / L-934 / L-590
