# #230 テンプレート管理をハンバーガーへ移す

## 背景

カード本文: テンプレート管理をハンバーガーメニューから開けるようにする。アイテム追加の画面からは、テンプレート管理の表示をやめる。

現状:
- `app-item-template-create-panel` がアイテム追加（board / backlog）および AI 作成提案内にあり、select（適用）と admin 向け「テンプレート管理」トグル＋CRUD が同居
- ハンバーガー（`HEADER_MENU_CATALOG`）にはテンプレート項目が無い
- テンプレート CRUD API は既存（admin 必須）。変更不要の想定
- ハンバーガーの `hiddenIds` 許可リストは BE `header_menu.go` にある。新規 catalog id は **FE と BE の両方** に足す

### 再現（受け入れの前提）

1. admin でボードを開き、列の「アイテムを追加」→「テンプレート管理」が出ることを確認（現状）
2. 変更後: 追加ダイアログに管理 UI が無く、ハンバーガーから管理画面へ行ける

## ゴール

- admin がハンバーガーから現在プロジェクトのテンプレート CRUD（追加・編集・削除・並び替え）を行える
- アイテム追加ダイアログ（board / backlog）からテンプレート管理 UI を除去する（テンプレート **選択** は残す）
- 非 admin は従来どおり管理入口を見ない

## 非ゴール

- テンプレート API・権限モデルの変更
- AI 提案カードのテンプレート **選択** の廃止（管理 UI だけ外す。選択は残してよい）
- メニューの並びカスタム UI の改修（hiddenIds に乗る新規 catalog id のみ）

## 推奨方針

**A: `/item-templates` ページ＋ハンバーガー `open_item_templates`。create-panel は選択専用にする**

1. **メニュー:** `HeaderMenuItemId` に `open_item_templates`（ラベル「テンプレート管理」）。`pageKinds`: board / backlog / itemDetail。`resolvePageKind` の secondary shell に `/item-templates` を board 扱いへ追加（他シェルと同様）。BE `header_menu.go` の **`boardBacklogHeaderMenuIDs` と `itemDetailHeaderMenuIDs` の両方** に同 id を追加（設定の hiddenIds PUT が拒否されないように）
2. **表示制御（一意）:** `visibleIds()`（actions）と `settingsCatalog()`（設定の候補）の **両方** で、admin のときだけ `open_item_templates` を含める（現状に admin 専用先例が無いので両経路を明示フィルタ）。`actionDisabled` だけで隠さない。他 `open_*` と同様、project 切替中は当該アクションも無効
3. **ページ:** `ItemTemplatesPage`（`ActiveProjectContext` で projectId）。コンポーネント `providers` に `ItemTemplatesCreateSession` を置き CRUD／並び替えを再利用。manage トグルは使わず **常時管理 UI**（markup は旧 panel から移植）。選択 select は置かない。プロジェクト切替時は `bindProjectSwitchReload` で再 load。非 admin 直リンク: CRUD は出さない（リダイレクトしない）。一覧 GET は member でも可能なので **load してよい**（テンプレ名は見えるが編集操作は無し＝案内＋読取）
4. **create-panel:** 管理ボタン・manage フォーム・`adminMessage`（CRUD フィードバック）を削除。select・listError・適用のみ。`.ts` の create/update/remove/DnD と `DragDropModule` / `isAdmin` 入力も削除し呼び出し側を整理。AI 提案カードも同じパネルのため管理は消える（管理の単一口はハンバーガー）
5. **回帰:** board/backlog の追加ダイアログに「テンプレート管理」ラベルが無いこと。ハンバーガー→ページで CRUD できること。非 admin にメニュー項目が無く、直リンクでも CRUD が無いこと

### 却下

| 案 | 理由 |
| --- | --- |
| ハンバーガーからモーダルだけ開く（ルート無し） | 他管理画面はルート。戻る・直リンク・二次シェル扱いでページの方が一貫 |
| create-panel に `manageEnabled` フラグで追加だけ隠す | AI 側に管理が残り入口が二重。単一口に寄せる |
| 管理を設定ページ内タブへ | カードはハンバーガー明示。設定肥大を避ける |

## 受け入れ

1. admin: ハンバーガーに「テンプレート管理」があり、現在プロジェクトのテンプレを追加・編集・削除・並び替えできる。プロジェクト切替で一覧が追従する
2. アイテム追加（board / backlog）にテンプレート **選択** はあるが、「テンプレート管理」・CRUD・`adminMessage` は無い
3. 非 admin: ハンバーガー（actions／設定候補）に当該項目が無く、追加画面にも管理 UI が無い（選択は従来どおり）。`/item-templates` 直リンクでは案内のみで CRUD 無し
4. メニュー設定で当該項目を隠しても BE が 400 にならない（許可 ID 同期）
5. 既存テンプレ API・権限は維持。回帰テスト緑

## 主な変更箇所

- `frontend/src/app/header-menu.ts` / `header-menu.component.ts`（catalog・navigate・admin 可視・切替中 disabled）
- `backend/internal/kanban/header_menu.go`（許可 ID）
- `frontend/src/app/app.routes.ts`（`/item-templates`）
- 新規 `item-templates` ページ（ts/html/css）＋ project switch reload
- `frontend/src/app/item-template-create-panel.html` / `.ts`（管理 UI・CRUD コード削除）
- 関連 spec（header-menu / board / panel / BE header_menu）

## 結果

- `/item-templates`＋ハンバーガー `open_item_templates`（admin のみ・BE 許可同期）
- create-panel は選択のみ。管理 UI はページへ移植
