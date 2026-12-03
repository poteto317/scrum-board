# カード #264 テンプレート管理画面の一覧行とボタン類のレイアウト 設計

## 背景

カード #264 は、「入力欄の下の『追加』ボタンと、その下に並ぶ行（『バグ報告』『調査タスク』）」のレイアウト修正を求めている。添付画像は取得できないが、行の文言（「バグ報告」「調査タスク」）、ドラッグハンドル・↑・↓・編集・削除の並び、入力欄の下の「追加」から、対象はテンプレート管理画面（`/item-templates`。`item-templates.html`・`item-templates.css`）と判断した。本番の同じ画面で、「追加」が入力欄と同じ全幅の灰色の既定ボタンになっていることを確認した（本番の一覧は空で行は表示されないので、行は検証用ページで再現して測った）。

## 原因

- `item-templates.html` のボタンには、「追加」も行内の ↑・↓・編集・削除もクラスが無く、ブラウザ既定の見た目になっている。アプリの共通のボタン（`.primary`・`.secondary`。`styles.css`）を使っていない。同じ並び替えと編集・削除を持つプロジェクト一覧（`projects.html`）は、行のボタンに `.secondary` を使い、行は `.project-row`・`.project-main`・`.project-actions` で組んでいる。
- 「追加」は `.item-template-manage`（`display: grid`）の子で、既定の `justify-items: stretch` により全幅に広がる。
- 行（`li`）の中のボタンは、クラスが無く、中身（`⋮⋮`・`↑`・`編集`）の大きさで高さと幅が決まる。
- 行の名前（`span`）は折り返しを許すので、長い名前は何行にもなり、ボタンが次の行へ落ちる。
- 無効のボタンは、グローバルの `button:disabled { opacity: 0.55 }` だけで見分けるので、灰色の既定ボタンの上では薄く、「押せない」のか「壊れている」のか分かりにくい。

### 修正前の測定

検証用ページ（スクラッチパッドの `harness264/`。DOM は `item-templates.html` の行を再現する）で、ビルド済みの `styles.css` と修正前の `item-templates.css` を読み込み、枠（検証用ページで幅を指定した外側の要素）を 600px・360px・240px・140px・100px にして測った。

- 「追加」の幅が枠の本文いっぱい（枠 600px で 560px。360px で 320px）。高さ 27px。
- 行内のボタンの大きさがばらばら: ドラッグハンドル 28×24、↑ と ↓ が 27×23、編集と削除が 44×27（枠 600px〜140px。100px では編集と削除が 42×48 に潰れる）。
- 長い名前（40 文字）の行が、枠 600px で 2 行・行の高さ 127px、360px で 3 行・148px、240px で 4 行・169px、140px で 10 行・360px（短い名前の行は 45px）。
- 無効の ↑・↓・ドラッグハンドルは `opacity: 0.55`。

## カードを閉じる条件

起票の「修正方針」と「確認事項」を条件にする。

1. 「追加」の幅が内容に合った幅になり（全幅ではない）、アプリの共通のボタン（`.primary`）の見た目になる。高さは `.primary` の既定のまま（実測 42px。プロジェクト一覧のヘッダーの「追加」と同じ扱い）。
2. 行内のボタン（ドラッグハンドル・↑・↓・編集・削除）の高さ（2.25rem = 36px）と最小幅（2.25rem）が揃う。↑・↓・編集・削除の見た目はアプリの共通のボタン（`.secondary`）に揃える。ドラッグハンドルは、プロジェクト一覧と同じく枠なし・背景なしにし、高さと最小幅を揃える（プロジェクト一覧のハンドルが持つ `padding` と、無効時の `cursor: not-allowed`・`opacity: 0.5` は、この画面では持たない）。
3. ボタンのまとまりが折り返さない幅（枠 440px 以上。下の「配置の理由」）で、行の文言とボタンが 1 行に並び、縦の中心が揃う（測定で差 ±0.5px 以内）。
4. 文言が長くても折り返さず、はみ出す分は省略表示（`…`）になる。管理者の行も、管理者でない人の読み取り専用の一覧も対象にする。
5. 行内の無効のボタン（端の ↑・↓、通信中の ↑・↓・編集・削除）は、押せないことが分かる見た目（背景・文字色の違い）で、文字のコントラストが 3:1 以上ある。カーソルは今のまま（グローバルの `wait`）。ドラッグハンドル・「追加」・編集中の保存・取消の無効の見た目は今のまま（範囲外）。
6. 画面幅を狭くしても、行が崩れない。枠 440px 未満では、ボタンのまとまりが文言の下の行へ折り返し、さらに狭い枠ではボタンのまとまりが複数行に折り返す（枠 240px で 2 行、140px で 3 行、112px で 4 行。まとまりの内側の幅は枠 − 58px）。枠 112px 以上では、行が親から横にはみ出さず、すべてのボタンが行の内側に収まり、潰れない。枠 112px 未満（本文 72px 未満。サイドバー展開の画面幅 320px で枠 100px）では、「編集」「削除」ボタン（幅 54px）が行の内側（枠 − 58px）から右へ最大 12px はみ出す（「配置の理由」の限界）。
7. 並び替え（ドラッグ・↑↓）・編集・削除は従来どおり動く（既存のテストが緑のまま）。
8. 同じボタンのクラス（`.primary`・`.secondary`）を使う他の画面（プロジェクト一覧・繰り返し・設定など）の見た目を変えない（`styles.css` と他の画面の CSS・HTML に差分が無いことで確かめる）。

## 決めたこと

用語: 「枠」は検証用ページで幅を指定した外側の要素の幅で、`.item-templates-page` の左右の余白（20px ずつ）を含む。実際の画面では、この画面は `.app-main`（サイドバー 220px、折りたたみ時 52px の右）に入り、AI ドックを開くとさらに狭くなる（L-1625）。画面幅 320px・サイドバー展開のとき、枠は約 100px（320 − 220）で、本文（余白を除く）は 60px になる。

アプリの共通のクラスを使い、グローバルの CSS は変えない。新しい規則はすべて `item-templates.css` の中で、この画面のクラスに限る（8 のため）。

### HTML

- 「追加」: `class="primary item-template-add"`。
- 行: 名前の `span` に `class="item-template-name"` と `[attr.title]="t.name"`（省略されても全文を見られる）。管理者でない人の読み取り専用の一覧（`.state-panel` の中の `<li><span>`）は、ボタンが無くカードが挙げた問題（ボタンの大きさ・無効の見た目）は当てはまらないが、同じ `ul.item-template-manage-list` の `grid-template-columns` と名前の省略が共有の規則として効くので、名前に同じクラスと `title` を付けて、長い名前の折り返しと行のはみ出しを防ぐ（共有の規則の副作用を、はみ出し対策として明示する）。↑・↓・編集・削除は `<div class="item-template-actions">` に入れ、それぞれ `class="secondary"` を付ける（プロジェクト一覧と同じ組み方）。ドラッグハンドルは既存の `drag-handle` のまま、名前の前に置く。
- 編集中の行は変えない（カードの要求の外）。↑・↓ の `(click)`・`(keydown)`・`[disabled]` の束縛は、`div` の中へ移すだけで、そのまま残す。

### CSS（`item-templates.css`）

- `.item-template-manage-list` に `grid-template-columns: minmax(0, 1fr)`。行（`li`）は `ul` のグリッドの子で、名前を折り返さないと、行の最小幅が名前の長さまで広がり、親からはみ出す（測定では、この宣言を外すと、枠が 140px でも行が 420px のまま）。
- `.item-template-add` に `justify-self: start`（内容に合った幅）。
- `.item-template-name` に `flex: 1 1 8rem`・`overflow: hidden`・`text-overflow: ellipsis`・`white-space: nowrap`・`text-align: left`。管理者でない人の一覧は `.state-panel`（`styles.css`。`align-items: center`・`text-align: center`）の中にあり、名前が行いっぱいに伸びると中央寄せになってしまうので、左寄せにする（管理者の一覧は `.state-panel` の外で、もともと左寄せ）。名前の幅は 8rem を下限に伸び縮みし、長い名前は `…` になる。`min-width: 0` は付けない（`overflow: hidden` で自動の最小幅が 0 になり、外しても測定値が変わらない。L-1626）。
- `.item-template-actions` に `display: flex`・`flex-wrap: wrap`・`gap: 6px`。枠が狭いときは、ボタンのまとまり（実測 200px）が名前の下の行へ折り返す（外すと枠 140px で行が親を超える）。
- `.item-template-actions button` に `height: 2.25rem`・`min-width: 2.25rem`・`padding: 0 0.75rem`、`.drag-handle`（`.drag-handle` の規則の中）に `height: 2.25rem`・`min-width: 2.25rem`。行のすべてのボタンの高さと最小幅を揃える（外すと高さが 18px と 22px に分かれる）。編集中の行の保存・取消には掛からない（セレクタを `.item-template-actions` の中に限る）。ハンドルには `padding` を付けない（既定の左右の余白に `min-width` が効いて 36px になり、外しても測定値が変わらなかった。L-1626）。`.item-template-actions button` の `min-width` は、この環境の測定では外しても変わらない（↑・↓ は文字 13px + `padding` 24px で 37px ≥ 36px）が、フォントの違いで矢印の幅が変わっても最小幅を保証するために残す（#263 の `white-space: nowrap` と同じ扱い。カードが「最小幅を揃える」を求めている）。`display`・`align-items`・`justify-content` は付けない。↑・↓・編集・削除は `.secondary` が既に `inline-flex`・中央揃えにしており、ドラッグハンドルは `.secondary` を持たないが、固定の高さの中央に中身の 1 つの文字が載るので、外しても測定値が変わらない（測定はハンドルを含む行で行った）。
- `.item-template-actions .secondary:disabled` に `opacity: 1`・`border-color: transparent`・`background: #f1f3ec`・`color: #7d8774`。グローバルの `button:disabled`（`opacity: 0.55`）より詳細度が高く、`.secondary:hover` の背景にも勝つ。通信中の無効も同じ見た目になる。カーソルは変えない（グローバルの `wait` のまま。カードは見た目の薄さだけを問題にしており、`wait` は通信中の意味を持つので、端の無効でも `wait` になる今の動きを保つ）。`border-color: transparent` は、外すと `.secondary` の灰色の枠が無効のボタンに出る（測定済み）。文字の対比は 3.36:1（`#7d8774` の `#f1f3ec` 上）。修正前の薄い無効のボタンは、`opacity: 0.55` を掛けた文字色で 2.08:1 だった。有効な `.secondary` の文字は 4.49:1。
- `.drag-handle`: `border: 0`・`background: transparent`・`color: var(--muted)`（枠・背景の見た目はプロジェクト一覧のドラッグハンドルに合わせる。`padding` と無効時の見た目は合わせない）。`cursor: grab` は既存のまま。ハンドルの無効の見た目は変えない（背景が透明で、グローバルの `opacity: 0.55` のまま）。

### 配置の理由

行を「ドラッグハンドル / 名前 / ボタンのまとまり」の 3 つにし、`li` は既存の `flex-wrap: wrap` のまま、名前に `flex: 1 1 8rem` を与える。広いときは 1 行（名前がボタンの左で伸びる）、狭いときはボタンのまとまりが次の行へ折り返す。名前だけが省略され、ボタンは潰れない。1 行になる下限は、ハンドル 36px + 名前の下限 128px + ボタンのまとまり 200px + 行の gap 16px + 行の余白と枠 18px = 398px（行の幅）で、枠にすると 440px（余白 40px、行の枠 2px を足す）。測定でも、枠 440px で 1 行、360px で折り返しになる。プロジェクト一覧の行（`.project-row` も `align-items: center`。`baseline` なのは名前まわりの `.project-main` の内側だけ）と同じく、この画面の行も縦中心を揃えるため `align-items: center` のままにする。枠が 112px 未満になると、「編集」「削除」ボタン（幅 54px。`.secondary` の枠と `padding: 0 0.75rem` と 2 文字分）が行の内側からはみ出す（行の内側 = 枠 − 40px − 18px）。この幅は、画面幅 320px・サイドバー展開（枠 100px）にあたる。ボタンの幅を縮める（`padding` を狭い幅だけ小さくする）ことは、カードの「最小幅を揃える」と相反するので、限界として記録し、別カード候補にする。AI ドックを開いた幅は、枠の幅で代表させ、別には測らない。「追加」は、プロジェクト一覧のヘッダーの「追加」（`.primary`）と同じく内容幅にする（カードは、全幅にするなら他の画面と合わせる、とも書いているが、他の画面の `.primary` は全幅ではない）。

## 範囲外（別カード候補）

- ドラッグハンドルのアイコン・並び替えの動作そのもの。
- プロジェクト一覧・繰り返し・設定などの画面（共通のクラスは変えない）。
- 編集中の行（入力欄・テキストエリア・保存・取消）の見た目。
- 通信中の「追加」・保存（`.primary`）の無効の見た目、ドラッグハンドルの無効の見た目、無効時のカーソル（今のまま）。再試行ボタン。
- 枠 112px 未満での「編集」「削除」のはみ出しの解消。
- グローバルの `button:disabled`（`cursor: wait`・`opacity: 0.55`）の見直し（他の画面に影響する）。
- 無効の `.secondary` の見た目をほかの画面（プロジェクト一覧の ↑↓ は無効時に `opacity: 0.55` のまま）と揃えること。この画面だけ `#f1f3ec`・`#7d8774` の直書きで差が出るが、共通の `styles.css` へ上げると他の画面に影響するため、別カード候補にする（上げるときは各画面の見た目を測り直す）。
- 実機（スマートフォン）での目視。

## テスト

### 自動テスト

- `item-templates.spec.ts`（既存に追加）: 要素を、CSS が束縛するクラス（`.item-template-manage-list`・`.item-template-add`・`.item-template-name`・`.item-template-actions`）から取る（L-1627。タグ名や親子には頼らない）。管理者の画面で次を確かめる。「追加」が `primary` と `item-template-add` を持つ。各行に、`drag-handle` のボタンと、`.item-template-actions` の中の 4 つのボタン（↑・↓・編集・削除）があり、4 つとも `secondary`。行の名前が `.item-template-name` で、`title` が名前と同じ。管理者でない人の一覧の名前も `.item-template-name` で `title` を持つ。先頭の行の ↑ と末尾の行の ↓ が無効。↑ と ↓ のボタンで、押しっぱなし（`repeat: true`）の `Enter` の `keydown` が `defaultPrevented` になる（`onMoveKeydown` の束縛が残っていることを固定する。束縛を外す変異で赤になる）。
- `scripts/check-dialog-modal-open-css.mjs`: `item-templates.css` の次を固定する（`ruleDeclares`。`@media` の中は数えない）。`.item-template-manage-list` の `grid-template-columns: minmax(0, 1fr)`、`.item-template-add` の `justify-self: start`、`.item-template-name` の `flex`・`overflow`・`text-overflow`・`white-space`・`text-align`、`.item-template-actions` の `display`・`flex-wrap`、`.item-template-actions button` の `height`・`min-width`・`padding`、`.item-template-actions .secondary:disabled` の `opacity`・`background`・`color`・`border-color`、`.drag-handle` の `height`・`min-width`・`border`・`background`。固定しないもの: `gap`（間隔の好み）、`.drag-handle` の `color`（見た目の好み）。「変異テスト」の CSS の対象は、この契約の対象と同じ宣言に限る。契約の限界は #254〜#263 と同じ（セレクタ・リストでの上書きは検出できない）。
- 変異テスト: HTML のクラスを外す（`primary`・`item-template-add`・`secondary`・`item-template-name`・`item-template-actions`）、`title` を外す、行のボタンを `.item-template-actions` の外へ出す、`(keydown)` の束縛を外す、契約の対象の CSS の宣言を 1 つずつ外す・書き換える・`@media` へ移す、でそれぞれ赤になる。

### 手動検証

検証用ページで `getBoundingClientRect`・`Range.getClientRects`・`scrollWidth` / `clientWidth` を測る。枠 600px・440px・360px・240px・140px・112px・100px（管理者の行は `main.item-templates-page > .item-template-manage > ul`、読み取り専用の行は `main.item-templates-page > .state-panel > ul` で組む）で、「追加」の幅と高さ、行のボタンの高さと幅、名前の行数・省略・縦中心、行が親からはみ出さないこと、各ボタンの右端が行の内側の右端以内であること（`li` の `scrollWidth` と `clientWidth`、ボタンの右端と `li` の内側の右端）を測る。他の画面への影響は、`git diff` で `styles.css` と他の画面の CSS・HTML に差分が無いことで確かめる。足した宣言は 1 つずつ外した状態でも測る（L-1626。`button` には `transition: background, color` があるので、背景色・文字色は transition を切ってから読む）。「検証結果」に、宣言ごとに「外したときの変化」の表を書き、変化の無い宣言は削除する（契約・設計書の記述も）。実装前の測定で、`.item-template-manage` の `grid-template-columns`・`.item-template-name` の `min-width: 0`・ボタンの `display` 等は変化が無く、削除済み。

### 検証結果

検証用ページ（スクラッチパッドの `harness264/`）に、実際の `item-templates.html` と同じ入れ子（管理者側は `main.item-templates-page > .item-template-manage > ul`、読み取り専用側は `main.item-templates-page > .state-panel > ul`）を組み、ビルド済みの `styles.css` と実装後の実際の `item-templates.css` を読み込んで測った（`button` の `transition` は切って読んだ）。

| 枠 | 追加 | 行 | 名前（長い行） | まとまりの行数 | ボタンの右端と行の内側 | 縦中心の差 |
| --- | --- | --- | --- | --- | --- | --- |
| 600px | 58×42 | 560×54 | 1 行・省略（行の `scrollWidth` 558 = `clientWidth` 558） | 1 | 内側（余り 0 以上） | 0 |
| 440px | 58×42 | 400×54 | 1 行・省略（398/398） | 1 | 内側 | 0 |
| 360px | 58×42 | 320×98 | 1 行・省略（318/318） | 1（名前の下の行） | 内側（余り 101.9px） | 0 |
| 240px | 58×42 | 200×140 | 1 行・省略 | 2 | 内側（余り 41.9px） | - |
| 140px | 58×42 | 100×211 | 1 行・省略 | 3 | 内側（余り 1.9px） | - |
| 112px | 58×42 | 72×253 | 1 行・省略 | 4 | 内側（余り 0） | - |
| 100px | 58×42 | 60×253（`scrollWidth` 62 > `clientWidth` 58） | 1 行・省略 | 4 | 12px はみ出す（限界） | - |

- すべての枠で、行のボタンの高さは 36px、幅はハンドル 36px・↑ と ↓ が 37px・編集と削除が 54px。読み取り専用の行は、すべての枠で名前が 1 行・左寄せ（名前の左端 = 行の内側の左端）で、行が親からはみ出さない（`scrollWidth` ≤ `clientWidth`）。
- 「追加」は 58×42px（修正前は枠 600px で 560×27px）。省略表示（`…`）は、スクリーンショット（枠 440px）で「とても長いテンプ…」になることを目視した。無効の ↑・↓ は、背景が薄い灰色で枠が無い見た目になり、有効のボタンと見分けられる。
- 枠 140px 以下では、名前の基準の幅（8rem）が同じ行に入らないので（折り返した後の名前は、自動の最小幅が 0 なので 8rem を下回って縮む）、ハンドルだけが 1 行目、名前が 2 行目、ボタンのまとまりが 3 行目以降になる（縦中心の差は、折り返さない枠 440px 以上で測る）。
- 限界: 枠 112px 未満（画面幅 320px・サイドバー展開の枠 100px）で、「編集」「削除」が行の内側から右へ 12px はみ出す。実機（スマートフォン）の目視と、AI ドックを開いた幅は確認していない。

宣言ごとの「外したときの変化」（枠 600px・360px・240px・140px・112px・100px の測定と、無効のボタン・ハンドルの計算済みの色）:

| 規則 | 宣言 | 外したときの変化 |
| --- | --- | --- |
| `.item-template-manage-list` | `grid-template-columns` | 行が 560px から 690px に広がり、親からはみ出す |
| `.item-template-add` | `justify-self` | 「追加」が全幅（560px）になる |
| `.item-template-name` | `flex` | 名前が内容幅になり、行内の配置が変わる（名前 55px 等） |
| `.item-template-name` | `overflow` | 長い名前が行を 680px に広げる |
| `.item-template-name` | `text-overflow` | 測定値は変わらない（`…` の有無は見た目だけ。スクリーンショットで確認） |
| `.item-template-name` | `white-space` | 長い名前が 3 行になる |
| `.item-template-name` | `text-align` | 読み取り専用の名前が中央寄せになる |
| `.item-template-actions` | `display` | ボタンが縦に並び、名前の幅が変わる |
| `.item-template-actions` | `flex-wrap` | 枠 240px 以下でまとまりが折り返さず、行からはみ出す |
| `.item-template-actions` | `gap` | ボタンの間隔が変わり、名前の幅が変わる |
| `.item-template-actions button` | `height` | ボタンの高さが 18px と 22px に分かれる |
| `.item-template-actions button` | `min-width` | 変わらない（残す理由は「決めたこと」） |
| `.item-template-actions button` | `padding` | ボタンの幅が変わり、名前の幅が変わる |
| `.item-template-actions .secondary:disabled` | `opacity` | `0.55` になる（薄くなる） |
| 同上 | `border-color` | 灰色の枠が出る |
| 同上 | `background` | 背景が `#fffefa` になり、有効のボタンと同じになる |
| 同上 | `color` | 文字が `#6e7a65` になり、有効のボタンと同じになる |
| `.drag-handle` | `height` | ハンドルの高さが 18px になり、揃わない |
| `.drag-handle` | `min-width` | 狭い枠でハンドルの幅が 35px になり、名前の幅が 1px 変わる |
| `.drag-handle` | `border` | 既定の 2px の枠が出る |
| `.drag-handle` | `background` | 既定の灰色の背景（`#efefef`）が出る |
| `.drag-handle` | `color` | 文字が黒になる（契約では固定しない） |

実装前の測定で変化が無かった `.item-template-manage` の `grid-template-columns`・`.item-template-name` の `min-width: 0`・ボタンの `display` 等と、実装後の測定で変化が無かった `.drag-handle` の `padding` は、削除した。

### 変異テストの結果

- 契約（CSS）: 契約の 20 の宣言を 1 つずつ「削除」「別の値に書き換え」した 40 回がすべて赤（各 1 件）。7 つの規則を 1 つずつ `@media (max-width: 375px)` の中へ移した 7 回がすべて赤（件数は、`.item-template-manage-list` 1・`.item-template-add` 1・`.item-template-name` 5・`.item-template-actions` 2・`.item-template-actions button` 3・`.item-template-actions .secondary:disabled` 4・`.drag-handle` 4）。セレクタ・リストの上書きは緑のまま（既知の限界）。元に戻した後は緑。
- テスト（HTML）: 「追加」から `primary`・`item-template-add` を外す、4 つのボタンから `secondary` を 1 つずつ外す、管理者・読み取り専用の名前から `item-template-name`・`title` を外す、`.item-template-actions` のクラスを外す、4 つのボタンを `div` の外へ出す、↑・↓ の `(keydown)` を 1 つずつ外す、の 14 回がすべて赤。名前の `span` を `div` に替えても緑のまま（タグ名に頼らない）。すべて元に戻し `cmp` で確認した。

## 影響範囲

テンプレート管理画面（`/item-templates`）の見た目と、一覧の行・「追加」のクラスだけ（編集中の行は変えない）。API・データ・並び替えや編集・削除の処理・他の画面は変えない。バックエンドの変更なし。
