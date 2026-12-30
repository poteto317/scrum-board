# プロジェクト一覧のレイアウト崩れ修正 設計書（#450）

## 背景・原因

スクラムかんばん #450「プロジェクトの一覧でレイアウトが崩れている場合がある」。

現在の `frontend/src/app/projects.css` と `frontend/src/app/project-members.ts` では、`.project-row` が `display: flex; flex-wrap: wrap; align-items: center;` になっており、次の条件の組み合わせで行ごとにレイアウトが崩れる。

1. **対象環境ラベルの有無による行構造の不整合**: `.project-platform-labels` が `flex: 1 1 100%` で `.project-main` と `.project-actions` の間に置かれているため、対象環境がある行では操作ボタン群が 3 段目に押し出され、ない行では `.project-main` と同じ段に入ったり不規則に折り返されたりする。
2. **折り返し時の左端のずれ**: `.project-platform-labels` と `app-project-members` は `padding-left: calc(1.5rem + 0.75rem)` でドラッグハンドルの右に揃えている一方、`.project-actions` が折り返したときは左インデントがなくハンドル直下にはみ出す。
3. **ドラッグハンドルの縦位置ずれ**: `.project-row` の `align-items: center` により、対象環境ラベルや操作ボタン、参加者パネルが複数段になるとドラッグハンドルが行全体の縦中央に移動し、先頭行（プロジェクト名）と揃わない。
4. **二重インデント回避の必要性**: `app-project-members` は `projects.html` からのみ使われており、`host` 側に `flex: 1 1 100%` と `padding-left: calc(1.5rem + 0.75rem)` を直書きして親のフレックス配置とハンドル幅に暗黙依存している。

## 目的・方針

- `.project-row` を **2 列の CSS Grid**（`grid-template-columns: 1.5rem minmax(0, 1fr)`）に変更し、ドラッグハンドルを 1 列目上端、その他の内容（`.project-main` / `.project-platform-labels` / `.project-actions` / `app-project-members`）を 2 列目に配置する。
- これにより、対象環境ラベルの有無、プロジェクト名・リポジトリ URL の長さ、`canManage` の有無（ボタン数）、参加者パネルの開閉、画面幅にかかわらず、**全行で左端の揃った予測可能な縦配置**にする。
- HTML の要素構造・ARIA 属性・キーボード操作順・ドラッグ＆ドロップ（CDK `cdkDrag` / `cdkDragHandle`）は変更しない。
- `app-project-members` の `:host` から親のフレックス配置とハンドル幅への依存（`flex: 1 1 100%`、`padding-left: calc(1.5rem + 0.75rem)`）を外し、2 列目に配置したときに二重インデントにならないようにする。

## 変更対象

1. `frontend/src/app/projects.css`
   - `.project-row`:
     - `display: grid`
     - `grid-template-columns: 1.5rem minmax(0, 1fr)`
     - `column-gap: 0.75rem`
     - `row-gap: 0.5rem`
     - `align-items: start`
     - `padding: 0.75rem 0` と `border-bottom: 1px solid var(--line)` は維持
   - `.drag-handle`:
     - `grid-column: 1`
     - `grid-row: 1`
     - 既存の `width: 1.5rem`、`cursor`、`border`、`background`、`color`、`padding`、`line-height` は維持
   - `.project-main`:
     - `grid-column: 2`
     - 既存の `min-width: 0`、`overflow-wrap: anywhere`、`display: flex`、`flex-wrap: wrap`、`gap: 0.5rem`、`align-items: baseline` を維持（`flex: 1 1 8rem` は不要なので削除）
   - `.project-platform-labels`:
     - `grid-column: 2`
     - `flex: 1 1 100%` を削除
     - `padding: 0` に変更（`calc(1.5rem + 0.75rem)` の手動インデントを廃止）
     - `display: flex`、`flex-wrap: wrap`、`gap: 3px 5px`、`margin: 0`、`list-style: none` 等は維持
   - `.project-actions`:
     - `grid-column: 2`
     - `min-width: 0`
     - 既存の `display: flex`、`flex-wrap: wrap`、`gap: 0.35rem` は維持
   - `.project-row > app-project-members`:
     - `grid-column: 2`
     - `min-width: 0`
   - `.project-repo-field`、`.project-repo-value`、`.project-row.is-active`、`.cdk-drag-preview`、`.cdk-drag-placeholder` 等は既存のまま維持

2. `frontend/src/app/project-members.ts`
   - `:host` の `flex: 1 1 100%` と `padding-left: calc(1.5rem + 0.75rem)` を削除（`display: grid`、`gap: 0.5rem`、`font-size: 0.85rem` は維持）
   - 単独利用時の表示やテストに影響がないこと（`app-project-members` は `projects.html` でのみ使用されていることを確認済み）

3. `frontend/src/app/projects.spec.ts`
   - `componentCss` を使い、以下の CSS 契約テストを追加する:
     - `.project-row` が `display: grid`、`grid-template-columns: 1.5rem minmax(0, 1fr)`、`align-items: start` であること
     - `.drag-handle` が `grid-column: 1`、`grid-row: 1` であること
     - `.project-main` / `.project-platform-labels` / `.project-actions` / `.project-row > app-project-members` が `grid-column: 2` であること
     - `.project-platform-labels` の `padding` および `padding-left` に `calc(` を含む手動インデントが残っていないこと
   - `app-project-members` の `:host` に `padding-left` と `flex` が残っていないことは、`componentCss` が `_nghost-*` を除去しないため `projects.spec.ts` では `_nghost-*` 属性から `document.querySelectorAll('style')` の該当 `:host` ルール（`[_nghost-*]`）を直接検証する（`padding-left` が空、`flex` が空であることを確認）。

## 対象外（今回しないこと）

- `projects.html` のマークアップ変更やボタン文言・配置順序の変更
- ヘッダーやサイドバー、他ページのスタイル変更
- バックエンドや API の変更

## 決めたこと

- フレックス折り返しを微調整するのではなく、2 列 CSS Grid に切り替えて構造的に崩れない配置にする。
- ドラッグハンドル幅（`1.5rem`）はグリッドの 1 列目で一箇所に定義し、`padding-left: calc(1.5rem + 0.75rem)` の重複を排除する。
- `componentCss` で CSS ルールの回帰を固定する（jsdom では実レイアウト計測ができないため、既存の `projects.spec.ts` と同じ方式に合わせる）。

## 確認した知見

- `L-792`: コンポーネント CSS に閉じ込め、グローバル CSS（`styles.css`）は変更しない。
- `L-1248`: 共通ボタンクラス（`.secondary` 等）は上書きしない。
- `L-8109`: 親レイアウト方向への暗黙依存（`app-project-members` の `flex: 1 1 100%` と `padding-left: calc(...)`）を取り除く。
