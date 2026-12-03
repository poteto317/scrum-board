# カード #266 アーカイブと繰り返しを、ハンバーガーメニューからサイドメニューへ移す 設計

## 背景

アーカイブ（`/archive`）と繰り返し（`/recurring`）の画面へは、今はヘッダー右端のハンバーガーメニュー（`app-header-menu`）の項目 `open_archive`・`open_recurring` からだけ入れる。カード #266 は、この 2 つをサイドメニュー（左のサイドバー、`.app-nav`）へ移すことを求めている（カードの本文は無く、タイトルだけ）。

## 現状

- サイドバー（`app.html` の `<nav class="app-nav">`）には、ボード・バックログ・スプリント・ロードマップの 4 つのリンクがある。幅を畳むと（`collapsed()`）ラベルの代わりに 16px のアイコンを出し、`aria-label` でラベルを残す。現在のページには `routerLinkActive="active"` と `ariaCurrentWhenActive="page"` が付く。
- ハンバーガーメニューの項目は `header-menu.ts` の `HEADER_MENU_CATALOG`（ID・ラベル・ページ種別）で決まり、`header-menu.component.ts` の `onActionClick` が各 ID で遷移し、`actionDisabled` がプロジェクト切り替え中の項目を無効にする。項目ごとの表示・非表示は、利用者がメニュー設定で選び、サーバーの `header_menu` に `hiddenIds`（隠す ID の一覧）として保存する。
- サーバー（`backend/internal/kanban/header_menu.go`）は、保存する `hiddenIds` の ID を許可リストで検査し、`open_archive`・`open_recurring` も許可している。フロントは、サーバーから受けた `hiddenIds` の ID をそのまま保持し（`cloneHeaderMenuPagePrefs`）、編集のときは配列に足し引きするだけなので、カタログに無い ID が残っていても壊れない。読み込みから保存までの経路（`cloneHeaderMenuPagePrefs`・`setHidden`・`cloneWorkspaceHeaderMenu`）に、カタログに無い ID を捨てる処理は無いことを確認した（`isCatalogItemId` は、`setHidden` で今回の編集の対象を検査するときだけ使う）。

## カードを閉じる条件

1. サイドバーに「アーカイブ」「繰り返し」のリンクが出て、押すと `/archive`・`/recurring` へ遷移する。
2. ハンバーガーメニュー（項目の一覧とメニュー設定の候補）から、この 2 つが無くなる。
3. サイドバーを畳んだ状態でも、アイコン＋`aria-label` で同じように使える。
4. 現在のページのリンクがアクティブ表示になる。
5. 既存のサイドバーの項目（ボード・バックログ・スプリント・ロードマップ）と、ハンバーガーメニューの他の項目の動作は変わらない。

## 決めたこと

- **サイドバーの並び。** 既存の 4 つの後ろに、アーカイブ、繰り返しの順に足す（ボード・バックログ・スプリント・ロードマップ・アーカイブ・繰り返し）。既存のリンクと同じ書き方（ラベルとアイコンの出し分け、`routerLinkActive`、`ariaCurrentWhenActive`、`aria-label`）にそろえる。
- **アイコン。** 畳んだ状態の SVG は、既存と同じ 16×16・`stroke="currentColor"`・`stroke-width="2"`。アーカイブは「蓋つきの箱」、繰り返しは「循環する矢印」の簡単な線画にする。クラスは `nav-icon nav-icon-archive`・`nav-icon nav-icon-recurring`（既存の `nav-icon-board` などと同じで、専用の CSS は無い）。
- **ハンバーガーメニューからの削除。** `HeaderMenuItemId` と `HEADER_MENU_CATALOG` から `open_archive`・`open_recurring` を外し、`onActionClick` の分岐と `actionDisabled` の条件からも外す。メニュー設定の候補も、カタログから作られるので同時に消える。
- **サーバーは変えない。** 許可リストに残す。理由: すでに利用者が保存した `hiddenIds` に、この 2 つの ID が入っているかもしれず、フロントはそれを保持したまま保存し直すので、許可リストから外すとその保存が 400 になる。残った ID は表示に影響しない（カタログに無いので無視される）。許可リストと保存済みデータの掃除は、別カードにする。
- **隠していた利用者。** これまでメニュー設定でアーカイブ・繰り返しを隠していた利用者にも、サイドバーには常に出る（サイドバーの項目は表示・非表示を選べない既存の挙動のとおり）。
- **プロジェクト切り替え中の無効化は引き継がない。** ハンバーガーの項目は切り替え中に無効だったが、サイドバーの既存のリンク（ボードなど）は切り替え中も無効にならない。今回の 2 つも、既存のリンクにそろえる（遷移先の画面は、切り替え中のプロジェクトを読み込み直す）。
- **ページ種別。** `resolvePageKind` は、`/archive`・`/recurring` を今までどおり `board` として扱う（メニューの項目の出し分けのため。変えない）。

## 範囲外（別カード候補）

- バックエンドの許可リストと、保存済みの `hiddenIds` からの `open_archive`・`open_recurring` の掃除。
- ゴミ箱・ユーザー・週報・設定・テンプレート管理・プロジェクトなど、ほかの項目の移動。
- サイドバーの項目の並び替え・表示の選択。
- 狭い画面（スマホ）でのサイドバーの見え方の調整（実機で確認していない）。
- プロジェクト切り替え中の無効化をサイドバー全体にそろえること。

## テスト

- `header-menu.spec.ts`（既存を更新）: カタログの ID の一覧（`catalogIdsForPageKind` の board と itemDetail）、`visibleMenuItemIds` の期待値から、`open_archive`・`open_recurring` を除く。空の設定のときの項目数（`toHaveLength`）は、board を 8 から 6、itemDetail を 11 から 9 にする。`isCatalogItemId('open_archive')`・`isCatalogItemId('open_recurring')` が偽になる確認を足す。
- `header-menu-session.spec.ts`（既存に追加）: サーバーから受けた `hiddenIds` に `open_archive`・`open_recurring` が残っていても、別の項目を隠して保存し直したときの PUT の内容に、その 2 つが保持される。
- `app.spec.ts`（既存を更新・追加）: (1) サイドバーのリンクの一覧（`href` とラベル）を、ボード・バックログ・スプリント・ロードマップ・アーカイブ（`/archive`）・繰り返し（`/recurring`）の 6 つ、この順にする。(2) 畳んだ状態の `aria-label` の一覧も、同じ 6 つ・同じ順にする。(3) 追加: ハンバーガーを開いても `#header-menu-item-open_archive`・`#header-menu-item-open_recurring` が無く、メニュー設定の候補にも出ない。(4) 追加: `/archive`・`/recurring` を開いたとき、サイドバーの対応するリンクだけが `active` で `aria-current="page"` になる。
- `recurring.spec.ts`（既存を更新）: `describe('Header open_recurring')` の 3 件のうち、`catalogLabel('open_recurring', …)` の件は削除する（カタログから外れると ID 文字列が返って失敗するため）。`resolvePageKind('/recurring')` と、`/recurring` のルート（`authGuard` 付き）の 2 件は残し、`describe` の名前を「繰り返し画面の入口」のように直す。`describe('App host open_recurring wiring')` は、サイドバーの確認を `app.spec.ts` に集めるので削除する（`#header-menu-item-open_recurring` を前提にしているため）。
- `archive.spec.ts`（既存の `describe('Archive route')` に 1 件追加）: `/archive` のルートが `authGuard` 付きであること（サイドバーが唯一の入口になるため。既存は存在の確認だけ）。`trash.spec.ts` に `open_archive` を前提にした箇所は無く、変更しない。
- 変異テスト: サイドバーのリンクを 1 つずつ消す／`routerLink` を取り違える、カタログに戻す、`aria-label` を外す、`routerLinkActive` を外す、`ariaCurrentWhenActive` を外す。変異の前後は、対象ファイルをスクラッチの新しいディレクトリ（`mktemp -d`）へ退避し、元に戻して `cmp` で一致を確かめる（`git checkout` / `git restore` は、同じファイルの未コミットの変更を消すので使わない）。それぞれ赤になることを確認する。

## 影響範囲

フロントエンド（`app.html`・`header-menu.ts`・`header-menu.component.ts` と各 spec）と、`README.md` の機能一覧（「ヘッダーの「アーカイブ」から参照」を「サイドバーの「アーカイブ」から参照」に直す）。API・データ・バックエンドは変えない。過去の設計書・プラン（`docs/superpowers/` 以下）は履歴なので直さない。

## 実施状況

プランの実施状況に記録した（赤→緑、変異テスト、`npm test` 157 ファイル・1952 件、`npm run build` 成功）。実機の目視は未実施。
