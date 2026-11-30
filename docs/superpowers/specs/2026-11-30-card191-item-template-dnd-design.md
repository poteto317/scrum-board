# #191 アイテムテンプレートの並び替え（DnD）

## 背景

#168 でプロジェクト単位のアイテムテンプレート CRUD を入れた。`position` は一覧ソートと作成時の末尾採番に使うが、PATCH では拒否し、管理 UI にも DnD が無い。本カードで並び替えを追加する。

## 決めたこと

| 事項 | 採用 | 理由 |
| --- | --- | --- |
| API | `PUT /api/item-templates/order?projectId=` 本文 `{ templateIds: number[] }` | projects / columns の order API 形をコピー。PATCH position は #168 契約を維持 |
| 成功応答 | `200 { "templates": ItemTemplate[] }`（新しい position 順） | projects の `{ projects }` と同型 |
| 認可 | 管理者のみ（API・UI） | #168 CRUD と同じ。projects reorder（認証ユーザ全員）の権限はコピーしない |
| 集合契約 | 当該プロジェクトの全テンプレ ID を過不足・重複なく並べる。不一致は 409 | projects と同パターン |
| 他プロジェクト ID | 集合に他 project の ID が混ざっても「全集合と不一致」として 409 | PATCH の 404 より order の集合契約を優先（部分適用しない） |
| 不正入力 | 空配列・非正整数・JSON 不正・重複 ID・未知フィールドは 400 | L-044。409 は集合不一致専用 |
| UI | board / backlog 両方の `ItemTemplateCreatePanel` 管理リストに CDK DropList + ↑↓ | #168 と同様に両作成経路へ同等 UI |
| 楽観更新 | `draftOrder` で表示し、失敗時は draft クリアのみ（GET 再読込なし）。成功時は応答の `templates` で session を更新 | projects.ts と同じ |
| ガード | 既存の `saving` フラグを reorder でも立て、CRUD・アイテム追加・DnD・↑↓ を相互に無効化。`event.repeat` の Enter/Space は無視 | #168 L-653 と projects の busy / L-408 |
| OpenAPI | ルートと schema を追加 | リポジトリ規約 |

## 振る舞い

1. 管理者が管理パネルでドラッグ（または↑↓）すると、表示順が即変わり `PUT …/order` を送る。
2. 成功時は応答の `templates` で session の一覧を置き換える（別途 `load()` GET はしない）。
3. 失敗時はエラー表示し、`draftOrder` を捨てて失敗前の session 一覧に戻す。
4. メンバーは管理パネルを開かない（#168 のまま）。セレクトの option 順は `position` 順。

## 受け入れ条件

1. admin が board / backlog いずれかの管理パネルで DnD / ↑↓し、成功応答後も（再読込後も）同じ順。
2. 非 admin は並び替え UI も API も使えない（403）。
3. ID 集合不一致は 409。空・重複・非正整数・不正 JSON・未知フィールドは 400。
4. 作成ダイアログのセレクト option 順が新しい position 順になる。
5. BE・FE 試験で 1〜4 を固定する。加えて (a) session 単体で reorder→Api 呼び出しと saving 相互ブロック（親のアイテム追加 busy 含む）、(b) board **と** backlog で panel→session 配線、(c) `event.repeat` 無視を試験する。

## 範囲外

- #190 変数置換（済）
- #192 AI 経路
- #193 POST templateId
- コマンドテンプレートの DnD

## 知見

- **L-060** 組み立て配線（session → Api → panel）を試験で固定
- **L-653** saving / busy で多重送信防止
- **L-044** 不正入力は 400、集合不一致は 409（部分適用しない）
- **L-934** `projectId` クエリ名
- **L-408** キーボード連打（`event.repeat`）を無視

## アプローチ比較（採用: A）

- **A（採用）**: `PUT …/order` + CDK（API/UI 形は projects、権限は #168）
- **B**: PATCH に position を解禁 — #168 明示拒否と衝突
- **C**: フロントだけの localStorage 順 — 永続要件に反する
