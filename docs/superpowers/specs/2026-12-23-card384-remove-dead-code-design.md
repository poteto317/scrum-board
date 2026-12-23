# 使われていないコードを削除する 設計

カード: https://scrum-board-ajs5phscdq-an.a.run.app/items/384?project=1

## 目的

どこからも参照されていないコードと、スペックからしか呼ばれていない関数を消す。削除が中心で、振る舞いは変えない。

調べ方は次のとおり（`staticcheck` は手元に無いので使っていない）。

- Go: 各パッケージを `go/types` で型検査し、`main`・テスト関数・他のパッケージから参照される名前を起点にたどって、届かない宣言を出した（引数は出ないので、消す関数が渡していた引数は呼び出しを読んで確かめた）。あわせて語の検索で `go:linkname`・文字列の参照・`scripts/`・`cmd/` を確かめた。写しに Go の削除を適用して `go vet ./...` が通り、連鎖して使われなくなる宣言が無いことも確かめた。
- TypeScript: 言語サービスの `findReferences`（テンプレートは語の検索）と、`tsc --noEmit --noUnusedLocals`。

カードの一覧は、今のコードでもすべて使われていない。カード #379〜#383 で新しく使われなくなった宣言や、逆に使われるようになった一覧の名前は見つからなかった。

## 変えないこと

- 画面の見た目、API の応答、SQL、エラー文言。
- 本番のコードが呼ぶ関数の中身と名前。テストが見ている id・公開フィールド・テスト用のフック。

## 変わること（決めたこと）

1. **カードに無い未使用のコードも 3 つ消す。** どれも本番・テスト・テンプレートのどこからも参照が無い。
   - `user.go` の `ErrForbidden`（403 の応答は文言の定数 `msgForbidden` などで返している。`internal` なので外からも使えない）
   - `header-menu.ts` の `isItemVisible`（テンプレートが呼ぶのは、コンポーネントの同名のメソッド）
   - `api-keys-settings.ts` の型 `ApiKeysSettings`
2. **本番のコードの未使用の import も 4 つ消す**（下の表）。型検査が未使用と報告するもので、実行結果は変わらない。
3. **スペックからしか呼ばれていない 4 つの関数は、すべて消す。**

| 関数 | 本番が使うもの | 判断と理由 | スペック |
| --- | --- | --- | --- |
| `isSprintMetaDirty` | `buildSprintMetaPatch`（変更が無ければ null） | 消す。変更の有無は本番では patch の有無で決まる。ベロシティは別の経路（`parseOptionalSprintVelocityInput`）で保存し、差分の判定を使う本番のコードは無い | ケースを消す。「変更なしは null」「goal の差分」は `buildSprintMetaPatch` のケースが確かめている |
| `httpUrlValidator` | `parseRelatedDraft` / `isHttpUrl` | 消す。フォームの検証器として使う画面が無い | 検証器の確認だけを消す。https の URL は通り、URL でない文字列などは拒むことは `parseRelatedDraft` のケースが確かめている |
| `sanitizeAttachmentAlt`（TS） | `sanitizeAttachmentName(alt, 'image')` | 消す。中身は本番の呼び出しそのもの | `buildAttachmentMarkup` を対象に書き直す。今は、空のときの `image` と、画像の記法での改行の除去を `buildAttachmentMarkup` の側で確かめていないため（改行の除去そのものは `buildFileAttachmentMarkup` のケースも確かめている） |
| `readSidebarWidthPx` | `readSavedSidebarWidthPx`（既定値は `app.ts` と CSS が持つ） | 消す。本番は「未設定」を区別する必要がある（L-1611） | `readSavedSidebarWidthPx` を対象に書き直す。未設定・数でない値は null、保存した値はそのまま、範囲外は上限に丸める。同じケースにある `applySavedSidebarWidthCss` の確認（数でない値、範囲外）は残す |

4. **`requestWithHeader` は `requestWithETag` に寄せる。** 違いは、`ifNoneMatch` が空のときに前者は空のヘッダーを設定し、後者は設定しないことだけ。`requestWithHeader` の呼び出しは `TestBoardMetaETag304` の 2 か所で、どちらも直前に空でないことを確かめた `etag` を渡すので、送るリクエストは変わらない。

## 新しい関数・ファイル

無し。

## 置き換える場所

### バックエンド（`backend/internal/kanban`）

| ファイル | 削除・変更 | あわせて直すもの |
| --- | --- | --- |
| `sprint.go` | `loadSprintItemsBySprint` | `loadSprintItemACLStubsBySprint` のコメントの「Chunking matches loadSprintItemsBySprint.」を、消した関数の説明を引き継ぐ文（スプリントの id を `sprintBatchSize` 件ずつに分けて、そのメンバーを読み、sprint id ごとに並び順で返す。メンバーが無いスプリントは項目が無い）に書き直す。同じコメントの「no item_numbers」は SQL の JOIN と合わないので、結合はするが読まないことに直す |
| `sprint.go` | `scanSprintItem` の引数 `lead ...any`（渡すのは消す `loadSprintItemsBySprint` だけ） | `slices.Concat` をやめて宛先を `rows.Scan` に直接並べる。コメントの `lead` の説明を消す。`slices` の import は他で使うので残す。宛先の順は変えない |
| `roadmap_access.go` | `requireRoadmapView` | 無し（`loadRoadmapProject` と `allowRoadmapView` は他でも使う） |
| `header_menu.go` | `normalizeGetWorkspaceHeaderMenu` | 無し（`normalizePageHeaderMenuGet` は他でも使う） |
| `pr_url.go` | `normalizePRURL` | 無し |
| `api_key.go` | `mintAPIKeyForTests` | import の `fmt` を消す |
| `user.go` | `ErrForbidden` | 無し |
| `history_import_test.go` | `fieldChanges` | 無し |
| `item_acl_test.go` | `ptrID` | 無し |
| `board_meta_handler_test.go` | `requestWithHeader` と直前のコメント。呼び出し 2 か所を `requestWithETag` にする | import の `net/http` と `net/http/httptest` を消す |
| `etag_reply_test.go` | `requestWithETag` にコメント（既定の管理者のセッションで送り、`ifNoneMatch` が空でなければ `If-None-Match` を付ける）を足す | 無し |

触るファイルには `gofmt` で整っていないものが元からある。ファイル全体の整形はしない。

### フロントエンド（`frontend/src/app`）

| ファイル | 削除・変更 | あわせて直すもの |
| --- | --- | --- |
| `item-link.ts` | `itemSolutionAppPath` | 無し |
| `sprint-detail-helpers.ts` / `.spec.ts` | `isSprintMetaDirty` とそのケース | スペックの import |
| `related-item.ts` / `.spec.ts` | `httpUrlValidator` と検証器の確認。ケース名は `compares items by identity` にする | `@angular/forms` の import（両方のファイル） |
| `description-link.ts` / `.spec.ts` | `sanitizeAttachmentAlt`。ケース `sanitizes alt and builds markup` を書き直す | スペックの import |
| `sidebar-width-prefs.ts` / `.spec.ts` | `readSidebarWidthPx`。2 つのケースを書き直す | スペックの import（`SIDEBAR_WIDTH_DEFAULT_PX` はスペックで不要になる。定数は `app.ts` が使うので残す） |
| `header-menu.ts` | `isItemVisible` | 無し |
| `api-keys-settings.ts` | 型 `ApiKeysSettings` | 無し（`createApiKeysSettings` は残す） |
| `sprint-detail-helpers.ts` | import の `validateSprintGoalScalars`（5 行目。次の行の `export ... from` は残す） | 無し |
| `item-autosave.ts` | import の `ItemInput` | 無し |
| `item-solution.ts` | import の `map` | 無し |
| `project-ai-chat-stream.ts` | import の `errorMessage` | 無し |

CSS とテンプレートは変えない（消す関数に対応する要素やクラスは無い）。`docs/superpowers/` の外に、消す名前を参照する文書は無い。過去の設計書・プランは書き換えない。

## 触らない場所と理由

- テスト用のフック（`clearAiChatDockWidthPx`、`setAiChatReopenModeReadOverrideForTests`、`consumeSSEForTest`、`WithAIRateLimiter` などの `With...` のオプション）: テストから差し替えるためのもの。`WithAPIKeyAttemptLimiter` と `WithFirebaseAttemptLimiter` は今はテストからも呼ばれていないが、同じ並びの差し替え口なので残す。
- 本番では呼ばれず、Go のテストから呼ばれる関数（`sanitizeAttachmentAlt`（Go）、`BuildAttachmentMarkup`、`BuildFileAttachmentMarkup`、`validateLinkPreviewURL`、`ReplaceLocalBoardOrigins`、`clone...` など）: メモリ実装のテストが使うものや、本番の SQL・画面側の処理に合わせた形を固定するものが混ざり、1 つずつの判断と検証の移し替えが要る。このカードの一覧に無いので扱わない（L-309）。
- コンポーネントのクラスのメンバー: スペックだけが読む公開フィールド（`board.ts` の `copyCommandAnnouncement` など）は、テストが見る。`backlog.ts` の `copyCommandAnnouncement` は誰も読まないが、`board.ts` と同じ形でそろえてあるので扱わない。
- `board.ts` / `backlog.ts` の `releaseDragOnDestroy`・`endDragWhenRowGone`・`closeCommandMenuWhenRowHidden`: 型検査は未使用と言うが、`effect` などの登録そのものが目的で、消すと振る舞いが変わる。
- `board.ts` / `backlog.ts` の `auth`（`inject`）、`header-menu-session.ts` / `list-filter-session.ts` の `saveInFlight`（書くだけで読まない）: 依存の解決や状態の管理の中にあり、宣言を消すだけの変更にならないので扱わない。
- スペックの中の未使用の変数と import: 元からあるもので、このカードで触るスペックに増やさないことだけを守る。

## テスト

- L-296: 書き直すスペック（`description-link.spec.ts` と `sidebar-width-prefs.spec.ts`）は、**関数を消す前に書き直して通す。** その後、`sanitizeAttachmentName` の改行の除去と `readSavedSidebarWidthPx` の丸めをそれぞれ一時的に壊し、書き直したケースが落ちることを確かめる。
- L-296: `scanSprintItem` の宛先の順のうち `Number`・`Title`・`ColumnID` と、閲覧・編集の入れ替わりは今の実 MySQL テストが見ていないので、書き換える前に `TestMySQLSprintMembersCarryWhatVisibilityTakes` とは別のケース `TestMySQLSprintDetailMembersKeepTheirColumns` を足して通し、2 つの宛先を入れ替えると落ちることを確かめる。
- バックエンド: 全件（`gotest.sh`）。実 MySQL の全件は最後に 1 回。
- フロントエンド: `npm test -- --watch=false` と `npm run build`。`tsc --noEmit --noUnusedLocals -p tsconfig.app.json` と `-p tsconfig.spec.json`（`-p` を付けないと、`files: []` の `tsconfig.json` を見て 1 件も調べない）で、触ったファイルに今回の削除による未使用が出ないことを確かめる。
- 消した名前を `docs/superpowers/` の外で語の検索にかけ、残っていないことを確かめる（Go の `sanitizeAttachmentAlt` と、コンポーネントのメソッド `isItemVisible` は残る）。

## 気をつける知見

- L-296（リファクタリングで検証が抜ける）: 上の「テスト」の順序で防ぐ。
- L-717（テストを移したあとに未使用の import が残る）: import の削除を表に含めた。
- L-309（共通化しない・触らない判断は根拠ごと記録する）: 「触らない場所と理由」に書いた。

## 範囲外

- 「触らない場所と理由」に挙げた、テストからだけ呼ばれる Go の関数の整理。
- `gofmt` による整形。
- 未使用を検出する仕組み（`staticcheck` や `noUnusedLocals`）の CI への追加。
