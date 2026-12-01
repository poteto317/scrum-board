# #227 AIチャットが全画面にしないと下の方が見切れる問題を解決する

## 背景

カード本文: 通常表示（FAB ドック）でやり取りを重ねると下（compose・直近メッセージ）が見切れる。全画面（`/ai-chat`・`layout=page`）では問題なし。スクロール不能が疑われる。

### 再現（受け入れの前提）

1. ボード等で FAB「AI」を開きドックパネルを表示（`AiChatFab` → `layout='dock'`）
2. 同一会話で user/assistant を十分多くする（受け入れの「長い履歴」定義参照）
3. デスクトップ幅（FAB 幅 `var(--ai-chat-dock-width)` のまま）で確認
4. 期待失敗: 一覧がスクロールできず／compose や直近ターンがパネル下端の外に消える
5. 対照: `/ai-chat` 全画面では同じ履歴が見える

### 調査メモ

- パネル／body は既に `overflow:hidden` + `flex:1; min-height:0`（`ai-chat-fab.css`）
- `.ai-chat--dock` の `.ai-chat-list` も `flex:1; overflow:auto; min-height:0`
- **欠けやすい段:** `app-project-ai-chat` カスタム要素ホストが flex 子として伸びず、内側の `.ai-chat--dock { height:100% }` が効かない（ホストに `display:flex; flex:1; min-height:0; height:100%` 等が無い）
- **原因確定:** fab-body 直下ホストのみ不足。修正は `ai-chat-fab.css` の `.ai-chat-fab-body > app-project-ai-chat`（dock 限定）。page はパネル固定高さ＋`overflow:hidden` が無いため本件の見切れは出ない（触らない）
- page は `ai-chat-page-body` の flex チェーンがホストまで届きやすい

## ゴール

- FAB ドックでメッセージ一覧だけスクロールでき、compose と直近ターンがパネル内に収まる／スクロールで届く
- 全画面（page）の既存挙動を壊さない

## 非ゴール

- FAB パネル幅・位置のデザイン刷新（幅・ブレークポイント変更なし。触るのは高さチェーンのみ）
- モバイル専用レイアウトの新設
- バックエンド変更
- 履歴サイドパネル／クレジットバナーの見た目刷新
- #162 stick-to-bottom の新規実装（既存挙動の退行確認のみ。受け入れ 4）

## 推奨方針

**A: ホストを含む FAB→chat の高さチェーンを通し、`.ai-chat-list` だけがスクロールする**

1. `app-project-ai-chat` ホスト（dock 時）に flex 子として伸びるスタイルを付与（原因確定フェーズで `:host` か fab-body 配下セレクタの一方に固定）
2. パネル全体はスクロールさせない（現状 `overflow:hidden`）
3. compose は thread 末尾の `flex-shrink:0` のまま
4. 原因確定フェーズでホスト欠落を確認し、別段が原因ならその 1 点に差し替え

### 却下

| 案 | 理由 |
| --- | --- |
| パネル全体 `overflow:auto` | compose が流れて入力が消える |
| compose `position:sticky` | チェーン修正で足りる。二重スクロールを招きやすい |

## 受け入れ

1. FAB ドック・長い履歴（**user+assistant を合わせて 40 メッセージ以上**、各 body は短文で可）で `.ai-chat-list` をスクロールし最古／最新（直近ターン）を見られる
2. その状態で compose（入力・送信）がパネル内に見える
3. 全画面でも同じ長い履歴で見切れない（退行なし）
4. #162 退行確認（dock）: 最下部付近では新規メッセージで stick-to-bottom；利用者が上にスクロール中は自動追従しない
5. 履歴トグル／クレジット・ブロックバナー表示時は実装後スポット確認（compose がパネル外に消えない）。専用マトリクスは不要
6. dock で list がスクロール可能かつ compose 可視を示す回帰（component/e2e/既存 contract 流儀のいずれか **1 本**）を追加し緑。汎用 CSS 契約の新設は既存 board 流儀がある場合のみ

## 主な変更箇所

- `frontend/src/app/ai-chat-fab.css`（`.ai-chat-fab-body > app-project-ai-chat`）
- 回帰テスト 1 本（受け入れ 6＝ホスト CSSOM 契約。受け入れ 1–2 の実スクロール／矩形可視は jsdom 外の手動スポット）

## 結果

- FAB dock ホストを `.ai-chat-fab-body > app-project-ai-chat` で flex 伸長。page 非接触。
- 回帰: `ai-chat-fab.spec.ts`（40 メッセージ + ホスト CSS 契約）
- 受け入れ 1–2: 手動スポット（ユニットは契約のみ）
