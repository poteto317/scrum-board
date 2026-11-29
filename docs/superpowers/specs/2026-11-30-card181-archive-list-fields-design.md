# カード 181: アーカイブ一覧は説明の全文を返さない

## 要件

`GET /api/archive` が、アーカイブ済みカードを `cardFields`（`description` と `solution` の全文）で読んでいる。件数に比例して応答と DB の転送が増える。

ボード一覧は既に `cardListFields`（説明は先頭 500 文字、`solution` は空文字）を使う。アーカイブ一覧も同じ列にする。

## 決めたこと

- `ListArchivedItems` の SELECT だけ `cardListFields` にする。
- 詳細取得、復元 (`RestoreArchivedItem`) の戻り、アーカイブ実行は全文のまま。
- 関連・ラベル・PR URL の付与と、閲覧できないカードを落とす処理は変えない。
- 応答の形は変えない。`description` は最大 `listDescriptionRunes`（500）個の Unicode コードポイント、`solution` は `""`。共有の Item スキーマは変えない。`GET /api/archive` の 200 の説明だけに「説明は先頭 500 文字（Unicode）、solution は空。全文はアイテム詳細」と書く。
- メモリの `ListArchivedItems` もボード一覧と同じ `listShaped` を通す。SQL だけ直してメモリが全文のままだと、ハンドラテストが切り詰めを検知できない。

## テスト

- 説明が 500 文字を超えるアーカイブカードをメモリに置き、`archived_at` をセットする。`GET /api/archive?projectId=1` の `description` が 500 文字、`solution` が空であること。
- 同じカードを `GET /api/items/{id}` で取り、`description` と `solution` が全文であること。
- `list_response_trim_integration_test.go` に、アーカイブ済みカードの `ListArchivedItems` が説明 500 文字・solution 空であることを、ボード一覧と同じ形で足す。

## 範囲外

- アーカイブ一覧のページング。
- 関連タイトルの全文。
- ボード一覧の 500 文字の変更。
