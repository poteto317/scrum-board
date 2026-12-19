# #354 説明編集プレビューの実装計画

仕様は同名の設計書を参照。対象は frontend/src/app 内。

1. description-view.spec.ts に解析後の通常段落が画像を含む場合のテストを書く。説明文と画像が同じ段落、複数段落、複数画像、リンク・ファイル・ブックマーク混在、コード内の記法、画像なし、見出し・リストを確認。description-view.ts に純粋関数 descriptionEditorPreview(blocks: DescriptionViewBlock[]): DescriptionViewBlock[] を追加。paragraph の image がなければ入力を返す。あれば通常段落内の text 以外を出現順に各1段落にして隣のリンク等と連結させず、他のブロックは保持する。入力は変更しない（L-1143）。関数と単体テストで1コミット。
2. description-blocks-editor.spec.ts の mountPreview で #354 と同じ本文＋空行＋画像を渡し、textareaに原文が残り .blocks-preview に文が重複しないこと、画像操作と解決策の従来表示を確認。description-rich-text.spec.ts で既定の閲覧表示に本文が残ることも確認する。description-rich-text.ts に descriptionEditorPreview 用の boolean input editorPreview（既定false）を追加し、blocks の computed で既存の buildDescriptionView の結果にだけ適用する。description-blocks-editor.html から attachmentField が description の時だけ有効にする（L-060）。配線とDOMテストで1コミット。
3. 各段階で frontend から npm test -- --watch=false --include='src/app/description-*.spec.ts' を変更前後に実行し、失敗と修正後の成功を確認。全体は npm test -- --watch=false と npm run build。設計書・計画は別コミット。
