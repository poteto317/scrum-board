# カード #225: プロジェクト選択をヘッダー中央へ移動する設計

## 背景

現状 `app-project-switcher` はボード／バックログの `.page-topbar` 中央のみ（#167 の grid）。グローバル `.app-header` には置いていない（`app.spec.ts` がヘッダー非表示を固定）。タイトルどおり、プロジェクト選択を **ヘッダー中央** に移し、ページ横断で常に同じ位置にする。

## 決めたこと（推奨案採用）

### スコープ境界

| やること | やらない |
|--|--|
| `app-project-switcher` を `app.html` の `.app-header` 中央へ 1 回マウント | ProjectSwitcher の選択ロジック／API 変更 |
| board / backlog の `.page-topbar` から switcher を外す（breadcrumb は残す） | サイドバー・ヘッダーメニュー項目の再設計 |
| `.app-header` を **CSS grid** `1fr auto 1fr` にし、右端は `.header-trailing`（`header-end` + `app-header-menu`） | 新規のプロジェクト CRUD UI |
| CSS 契約スクリプトをヘッダー中央配置向けに更新 | OpenAPI / backend |

### 方針

1. **配置（grid）:**  
   - `.app-header { display: grid; grid-template-columns: 1fr auto 1fr; }`  
   - brand → 左（列1）  
   - `app-project-switcher` → **列2** + `justify-self: center`（`margin-left: auto` は使わない）  
   - `.header-trailing` → 列3 + `justify-self: end`（内部は flex。右寄せは **grid の列3** で実現。メニューホストの `margin-left: auto` 依存は外す）
2. **1 インスタンス / 全 chrome:** `showChrome()` 時は sprints・roadmap 等でもヘッダーに switcher が見える（受け入れに含める）。
3. **page-topbar（必須）:** switcher 除去後、topbar は **breadcrumb 用の単純レイアウト**（例: `display: flex` または 1 列）。`1fr auto 1fr` と `> app-project-switcher` ルールは **styles.css から削除**。CSS 契約の `page-topbar grid center` / `page-topbar switcher column 2` は **削除**。breadcrumb ellipsis 契約だけ残す。#167 の「中央配置」知見の適用先は **`.app-header` に移管**（topbar 中央は廃止）。
4. **テスト更新（必須）:**  
   - `app.spec.ts`: 「ヘッダーに無い」→「`.app-header` 内・列中央（grid-column 2）に 1 つ」  
   - `board.spec.ts` / `backlog.spec.ts`: `renders the project switcher inside the page topbar` を **反転**（topbar 内に無い）  
   - `header-menu.component.spec.ts`: 正は **`header.lastElementChild === .header-trailing`** かつ **trailing 内の末尾が `app-header-menu`**（ホストが header 直下末尾である旧期待は捨てる）
5. **CSS 契約:** `check-dialog-modal-open-css.mjs` は `app.css` も読む。検査対象は `.app-header > app-project-switcher` の `grid-column: 2` + `justify-self: center`、および当該ブロックに `margin-left: auto` が無いこと。page-topbar switcher 条項は削除。

### 失敗時

| 種別 | 扱い |
|--|--|
| 狭幅で brand / 列2 / trailing が競合 | switcher ホストとトリガーに `min-width:0`、必要なら文字省略。header padding 既存の 680px 分岐は維持。大規模ブレークポイント再設計は別 Todo |
| trailing 右寄せが崩れる | 列3 + `justify-self: end` と trailing flex を直す |

## 受け入れ

1. chrome 表示時、`.app-header` 内に `app-project-switcher` がちょうど 1 つあり、スタイル上 **grid-column: 2** かつ **justify-self: center**
2. board / backlog の `.page-topbar` に `app-project-switcher` が無い（旧「topbar 内にある」テストは反転済み）
3. `.app-header` の末尾子は `.header-trailing`、その末尾子は `app-header-menu`
4. sprints / roadmap など chrome 付き画面でもヘッダー中央に switcher が見える
5. 関連ユニットテストと CSS 契約スクリプトが緑

## 知見

| ID / 要点 | 守ること |
|--|--|
| #167 grid 中央 | 中央パターンは維持するが **適用先は `.app-header`**。topbar への中央 grid は廃止 |
| flex/grid 子の寄せ | 右端クラスタは trailing + grid 列3。ホスト直下 flex の `margin-left:auto` 前提テストは捨てる |
| L-974 | OpenAPI 非接触 |

## 結果（実装後に追記）

#### ローカル検証
- `app-project-switcher` を `.app-header` 中央（grid-column:2）へ移設、board/backlog topbar から削除
- Node26: frontend `npm test` 1708 passed、CSS 契約 OK

#### PR 後
- CI・カード Done
