# #288 カバレッジ内訳の単位（ディレクトリ・ファイル・コンポーネント）実装プラン

設計: `docs/superpowers/specs/2026-12-06-card288-coverage-breakdown-units-design.md`

**Goal:** 手入力フォームとブランチ列を外し、内訳に `kind`（directory / file / component）を持たせて、選択した記録の内訳を種別ごとに一覧できるようにする。

**気をつける知見:** L-002（省略・null と空文字を区別。不正な kind は既定値に倒さず 400。保存済み JSON の kind 欠落は読み出しで directory を補う）、L-001（削除・取得失敗は既存の actionError / error で伝える）。

## Task 1: BE — kind の正規化と上限 500

ファイル: `backend/internal/kanban/coverage.go`, `backend/internal/kanban/coverage_test.go`

- [x] 定数 `maxCoveragePackageCount` を 500 に変更。`CoveragePackageKindDirectory = "directory"`、`CoveragePackageKindFile = "file"`、`CoveragePackageKindComponent = "component"` を追加。
- [x] `CoveragePackage` に `Kind string \`json:"kind"\`` を追加（応答・保存用。常に 3 値のいずれか）。
- [x] 入力用 `CoveragePackageInput{ Name string; Percent float64; Kind *string }`（json タグ `name` / `percent` / `kind`）を追加し、`CoverageRecordInput.Packages` の型を `[]CoveragePackageInput` に変える。
- [x] `NormalizeCoveragePackageKind(raw *string) (string, bool)`: nil → `directory`。非 nil は `strings.TrimSpace` 後に 3 値の完全一致なら その値、それ以外（空文字含む）は false。
- [x] `NormalizeCoveragePackages(in []CoveragePackageInput) ([]CoveragePackage, bool)` に変更し、kind を正規化して `CoveragePackage` に入れる。
- [x] `prepareCoverageRecordInput` の内訳エラー文を「パッケージ内訳は最大500件、名前1〜200文字、種別は directory / file / component、カバー率0〜100（小数第1位）で指定してください。」に変更。
- [x] テスト（`TestNormalizeCoveragePackages` を更新・追加）:
  - kind 省略（nil）→ `directory`、`"file"` / `" component "` → そのまま（trim 済み）
  - `""`、`"  "`、`"File"`、`"dir"` → false
  - 500 件は ok、501 件は false
  - `TestNormalizeCoveragePackages` の入力リテラルだけを `CoveragePackageInput` に直す（`TestCoveragePackagesJSONRoundTrip` は出力側の `CoveragePackage` のまま `Kind` を足す）

## Task 2: BE — 保存済み JSON の kind 補完

ファイル: `backend/internal/kanban/coverage_repo.go`, `backend/internal/kanban/coverage_test.go`（既存の `TestCoveragePackagesJSONRoundTrip` と同じ場所。`coverage_repo_test.go` は MySQL 統合テストのため使わない）, メモリ実装（`grep -n Packages backend/internal/kanban/*memory*.go` で確認し、Prepared をそのまま保存しているなら変更不要）

- [x] `decodeCoveragePackagesJSON` で、`Kind` が空の要素に `directory` を入れる。
- [x] テスト: `[{"name":"a/b","percent":12.3}]`（#287 形式）を decode → `Kind == "directory"`。`kind:"file"` 付きは保持。既存の round trip テストは kind 付きで期待値を更新。

## Task 3: BE — ハンドラーのテスト

ファイル: `backend/internal/kanban/coverage_handler_test.go`

- [x] POST に `packages:[{"name":"x","percent":1,"kind":"file"},{"name":"y","percent":2}]` → 201、応答の kind が `file` / `directory`。一覧 GET でも同じ。
- [x] POST に `kind:""` → 400、`kind:"File"` → 400、501 件 → 400（新規追加）。
- [x] POST に 500 件 → 201 で、一覧 GET の packages が 500 件（新規追加）。
- [x] 検証: `cd backend && go test ./internal/kanban/ -run Coverage -count=1` と `go vet ./...`。

## Task 4: OpenAPI / API 文書

ファイル: `docs/openapi.yaml`（`docs/api.md` に coverage の記述は無いため対象外）

- [x] `CoveragePackage` に `kind`（`type: string`, `enum: [directory, file, component]`、説明に「入力で省略・null は directory。応答では常にあり」）を追加。入力用の `CoveragePackageInput.kind` は OpenAPI 3.1 の書き方で `type: [string, 'null']`・`enum: [directory, file, component, null]`・`default: directory` とし、説明に「省略・null は directory、空文字は 400」と書く（3.1 では `nullable` は無効）。応答の required に kind を足すと入力側も必須になるため、入力用に `CoveragePackageInput`（kind 任意・nullable）を分け、`CoverageRecordCreate.packages.items` はそれを参照する。応答 `CoverageRecord.packages.items` は `CoveragePackage`（kind 必須）。
- [x] `packages` の `maxItems` を 80 → 500（Create と Record の両方）。説明を「ディレクトリ・ファイル・コンポーネント単位の内訳」に。
- [x] 検証: `python3 scripts/check-openapi-routes.py`（ルート整合）と YAML が読めること（`python3 -c "import yaml,sys;yaml.safe_load(open('docs/openapi.yaml'))"`）。

## Task 5: スクリプト — ディレクトリ + ファイルの内訳

ファイル: `scripts/parse-go-cover-packages.mjs`, `scripts/parse-go-cover-packages.test.mjs`, `scripts/upload-coverage-record.mjs`

- [x] `parseGoCoverBreakdown(text, { maxEntries = 500 } = {})` を新設し `{ packages, excluded, truncated }` を返す:
  - 関数行ごとに dir（dirname）と file（パスそのもの）の両方へ加算。name 200 文字超は除外し、`excluded` に除外した内訳の件数（ディレクトリ・ファイルの別に数えた一意の name の数。関数行の数ではない）を数える。設計書の「除外した件数」もこの定義に合わせて追記する。
  - ディレクトリ（name `localeCompare` 昇順、`kind:'directory'`）→ ファイル（同、`kind:'file'`）の順に並べ、`maxEntries` 超過分を切り詰め、`truncated` に切った件数。
- [x] 既存 `parseGoCoverPackages` は互換のため残し、`parseGoCoverBreakdown` のディレクトリ分だけを返す実装に寄せる（既存テストはそのまま通ること）。
- [x] `parse-go-cover-packages.mjs` に純関数 `breakdownReport({ packages, excluded, truncated })` を追加し、`{ fields: { packagesSent, packagesExcluded, packagesTruncated }, warnings: string[] }` を返す（warnings は excluded / truncated が 0 でないときだけ各 1 行）。
- [x] `upload-coverage-record.mjs`: `--from-go-cover` は `parseGoCoverBreakdown` を使う。`--percent` 経路は `{ packages: [], excluded: 0, truncated: 0 }`。POST 前に `breakdownReport` の warnings を `console.error` で出し、成功時 stdout JSON に `fields` を展開して入れる。
- [x] テスト（`parse-go-cover-packages.test.mjs` に追加）: 2 ディレクトリ・3 ファイルの入力で、並び・kind・平均値。`maxEntries: 3` で truncated = 2 かつディレクトリが残る。201 文字のパスで excluded > 0。`breakdownReport` が 0/0 なら warnings 空、excluded・truncated ありで 2 行・fields の値が一致。
- [x] upload の構文確認: `node scripts/upload-coverage-record.mjs --help` が終了コード 0。
- [x] 検証: `node --test scripts/parse-go-cover-packages.test.mjs scripts/parse-go-cover-total.test.mjs`。

## Task 6: FE — 型と内訳モデル

ファイル: `frontend/src/app/api.ts`, 新規 `frontend/src/app/coverage-breakdown.ts`, 新規 `frontend/src/app/coverage-breakdown.spec.ts`

- [x] `api.ts`: `export type CoveragePackageKind = 'directory' | 'file' | 'component'`。`CoveragePackage` に `kind: CoveragePackageKind`。入力型は `kind?: CoveragePackageKind`（`CoverageRecordInput.packages` 用に `CoveragePackageInput` を分ける）。`branch` 等は変えない。
- [x] `coverage-breakdown.ts`（純関数）:
  - `COVERAGE_KIND_ORDER = ['directory','file','component'] as const`、`COVERAGE_KIND_LABEL = { directory:'ディレクトリ', file:'ファイル', component:'コンポーネント' }`
  - `hasBreakdown(r) = (r.packages?.length ?? 0) > 0`
  - `pickBreakdownRecord(items, selectedId)`: `selectedId` の記録が items にあり内訳を持てばそれ、無ければ items の先頭から最初に `hasBreakdown` な記録、無ければ null
  - 以下 3 関数の record 引数は `CoverageRecord | null`。null のとき `availableKinds` は `[]`、`pickKind` は null、`breakdownRows` は `[]`（spec で確認）。
  - `availableKinds(record)`: ORDER のうち record に存在する種別
  - `pickKind(record, selectedKind)`: `selectedKind` が available に含まれればそれ、無ければ available[0]
  - `breakdownRows(record, kind)`: 該当 kind を `name.localeCompare` 昇順でコピーして返す
- [x] spec: 各関数の境界（選択 id が消えた、内訳無し記録の選択、種別のフォールバック、並び）。

## Task 7: FE — ページの変更

ファイル: `frontend/src/app/coverage.ts`, `coverage.html`, `coverage.css`, `coverage.spec.ts`

- [x] `coverage.ts`: `form`・`add()`・`saving`（`reloadForProjectSwitch` 内の `this.saving.set(false)` も）・`ReactiveFormsModule`・`FormControl` 等の import・`textLimit` import を削除。`pageBusy` は `busyId() !== null || projectSwitching()`。
- [x] signal `selectedRecordId = signal<number | null>(null)`、`selectedKind = signal<CoveragePackageKind | null>(null)`。computed `breakdownRecord = pickBreakdownRecord(items(), selectedRecordId())`、`breakdownKinds = availableKinds(...)`、`breakdownKind = pickKind(...)`、`breakdownRows = ...`。メソッド `selectRecord(id)`、`selectKind(kind)`。削除・再読み込み・切り替えでは選択に触らない（computed のフォールバックで選び直す）。
- [x] `coverage.html`:
  - フォームを削除。導入文を「API から登録された自動計算のテストカバレッジを表示します。推移グラフと、選んだ記録のディレクトリ・ファイル・コンポーネント別の内訳を一覧できます。」に。
  - `@else` 分岐（一覧がある場合）の中、推移グラフの直後に内訳節 `<section class="coverage-breakdown" aria-labelledby="coverage-breakdown-heading">`。見出し `内訳` + 対象記録の `createdAt | date:'yyyy/MM/dd HH:mm'` と全体％。種別ボタン（`type="button"`、`[attr.aria-pressed]`、`(click)="selectKind(k)"`）。表（aria-label `<日時> の<種別名>別カバレッジ`、列 名前 / ％、`@for (pkg of breakdownRows(); track $index)`）。
  - 記録一覧: ブランチ列（th / td）を削除。入れ子の内訳行を削除。操作セルに、内訳を持つ記録だけ「内訳」ボタン（`[attr.aria-pressed]="breakdownRecord()?.id === row.id"`、aria-label `<日時> の内訳を表示`）。削除ボタンの aria-label を `<日時> の記録を削除` に。日時は `row.createdAt | date: 'yyyy/MM/dd HH:mm'` をテンプレート内で組み立てる。
- [x] `coverage.css`: `.coverage-form` / `.coverage-note` / 入れ子内訳（`.coverage-packages-row` / `.coverage-packages`）の不要スタイルを削除し、`.coverage-breakdown`（節・種別ボタン列・表）を追加。既存のトークン（色・余白）を使う。
- [x] `coverage.spec.ts`:
  - 「add form を submit」テストを削除し、フォーム・ブランチ列が無いこと（`form.coverage-form` が null、th にブランチが無い）を確かめるテストに置き換え。
  - 内訳: 先頭記録が内訳無し・2 番目が directory+file を持つ → 節は 2 番目を表示、種別ボタンはディレクトリ / ファイルの 2 つ、ディレクトリ表示。ファイルを押すと行が切り替わる。別記録の「内訳」ボタンで切り替わり、その記録に file が無ければ directory に戻る。
  - 選択中の記録を削除 → 次の内訳を持つ記録に切り替わる。
  - 内訳を持つ記録が無ければ節が無い。読み込み中（応答前）は節が無い。
  - 一覧取得失敗 → error の再読み込みボタンが出て、内訳節は無い（L-001）。
  - 削除失敗 → `actionError`（role=alert）が出て、内訳節と一覧は残る（L-001）。
  - aria（期待値の日時は内訳・削除とも `new DatePipe('en-US').transform(createdAt, 'yyyy/MM/dd HH:mm')` で作り、時刻リテラルを置かない。タイムゾーン依存で落ちないため）: 内訳ボタンの aria-label が `<日時> の内訳を表示`、選択中だけ `aria-pressed="true"`。削除ボタンの aria-label が `<日時> の記録を削除`。種別ボタンの `aria-pressed`。
  - 既存の「package breakdown rows」テストは新しい節の検証に書き換え、既存の削除・プロジェクト切り替えテストの aria-label 参照を新しい文言に合わせる。
- [x] 検証: `cd frontend && node scripts/run-ng-test.mjs --include='**/coverage*.spec.ts'`、その後 `npm test -- --watch=false` 全体と `npm run build`。

## Task 8: 全体検証

- [x] `cd backend && go test -race ./... && go vet ./...`
- [x] `cd frontend && npm test -- --watch=false && npm run build`
- [x] `node --test scripts/parse-go-cover-packages.test.mjs scripts/parse-go-cover-total.test.mjs`
- [x] `node scripts/upload-coverage-record.mjs --help`（upload の構文・import 確認）
- [x] `python3 scripts/check-openapi-routes.py`

## 検証結果メモ

- `go test ./...` の `cmd/server`（`TestWithAKeyTheProjectChatUsesToolsThroughTheRealChatter`）は origin/main でも同じく失敗する既存の問題で、本変更とは無関係。
- `go test -race ./internal/kanban/` は AI チャット / refined 系テスト（`ai_chat_handler.go`・`ai_usage_*.go`・`refined_handler.go`）のデータ競合で失敗する既存の問題。本変更のファイルは含まれず、`go test -race -run Coverage ./internal/kanban/` は通過。
