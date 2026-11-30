# #192 AI 作成経路へのアイテムテンプレート適用

## 背景

#168 でボード／バックログの作成ダイアログにアイテムテンプレートを入れた。AI 提案の `item_create` 適用は `project-ai-proposal-card` → `Api.createItem` のみで、テンプレ未配線。

## 決めたこと

| 事項 | 採用 | 理由 |
| --- | --- | --- |
| UI | pending `item_create` に `app-item-template-create-panel`（セレクト＋admin 管理は #168 同型） | 再利用 |
| Session | **提案カード単位**で `providers: [ItemTemplatesCreateSession]`。`projectId` で `load` | 複数提案間の selectedId 干渉を防ぐ |
| 表示ドラフト | カードが `draftTitle`/`draftDescription` を持つ。初期値＝提案。テンプレ選択で雛形に置換。**なし選択で提案原文へ戻す**（`applyItemTemplate(null)` の空にはしない） | board フォームと違い提案を失わない |
| 適用 | `applyToItem` 直前に `proposalItemRequest` 結果の title/description をドラフトで上書きして `createItem` | 既存ルール関数は変更最小 |
| 無効 ID | 適用時一覧に無ければ提案原文 | 削除競合 |
| 変数 | #190 `{{url}}`→空 | 既存 |
| BE | 変更なし | #193 別 |

## 振る舞い

1. カード表示で session.load(projectId)。見出し・本文は draft（初期＝提案）。
2. テンプレ選択→ draft を雛形に更新。なし→提案原文へ復帰。
3. 適用→ createItem(draft)。読込失敗でも適用は提案原文で可。
4. admin のみ管理 CRUD。busy/saving はカードの適用中フラグと相互ブロック。

## 受け入れ条件

1. テンプレ選択→適用で作成が雛形（`{{url}}` 置換後）。
2. なし選択のまま適用、および一度選んでからなしに戻して適用、は提案原文。
3. 非 admin でもセレクト可。管理は admin のみ。
4. 一覧失敗でも適用は提案原文で成功できる。
5. 無効テンプレ ID 選択状態で適用すると提案原文。
6. `project-ai-proposal-card` 試験で 1・2・4・5 と saving 相互ブロックを固定（L-060 / L-653）。

## 範囲外

- #193 templateId / 提案 JSON 永続 / AI 自動選択

## 知見

- **L-060** 配線試験
- **L-044** / **L-002** 一覧失敗を空成功にしない
- **L-653** saving 相互ブロック
- **L-901** admin 副経路（管理 CRUD）
- **#190** applyItemTemplate

## アプローチ比較（採用: A）

- **A（採用）**: FE panel＋カード側ドラフト
- **B**: BE templateId — #193
- **C**: 提案生成時サーバ埋め — 過剰
