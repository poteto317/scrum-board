# #238 GET /api/board 応答削減 — 設計

## 目的
本番 `GET /api/board?projectId=1` が median ~167ms / ~261–269KB と突出しているのを、**board 応答のフィールド削減**で小さくし、同条件の再計測で改善を示す。

## 現状（2026-12-01 再取得）
- ~237 items、~269KB。description 平均 ~245（上限 500）
- ETag/304 あり、gzip は nginx
- 試算: board description 160 rune → ~23% 減。+ board のみ空フィールド除去 → ~28% 減（≥25% 達成）

## 方針（決めたこと）
1. **Board 専用** SQL: description を既存と同様 `LEFT(c.description, 160)`（MySQL 文字数。定数 `boardListDescriptionRunes=160`）。backlog/archive の 500 は据え置き。試算の「rune」は概算。
2. **Board 応答だけ**空の `solution` / `closeReason` / `prTitles` / 空配列の `prUrls` / `relatedItems` をエンコード前に落とす（board 専用 DTO または sanitize）。**共有 `Item` の json タグは変えない**（詳細・PATCH の wire 形を維持）。
3. FE: 既存 `normalizeItem` が欠落を補完するなら追加変更は最小。足りないフィールドだけ足す。
4. ETag **機構**は維持（ボディ変更で ETag **値**は変わる）。
5. OpenAPI は **GET /api/board** の説明に「description ≤160 rune・上記空フィールド省略可」を追記。共有 Item schema の必須は変えない。
6. **成功の必須条件**: 本番 Basic・`projectId=1`・5 回で **非圧縮**ボディ（`Accept-Encoding` なし、または解凍前ではなく非圧縮応答）の download bytes が改善前比 **≥25% 減**。gzip 有効時の転送量は参考。median/p95 も参考。
7. 詳細全文は `GET /api/items/by-number/{n}` のまま。

## 非ゴール
- フロント描画計測、Go gzip、description 完全削除、ページング、Done 列除外
- 共有 Item / 詳細 JSON の形変更
- DB クエリ最適化・インデックス（今回はペイロード）

## 受け入れ
1. Board のみ description ≤160 rune・solution 空。詳細は全文
2. Board JSON では空の対象フィールドが省略されうる。詳細 JSON は従来どおりキーが付く
3. ボードカードに短い description が表示される
4. 関連テスト緑。archive/backlog 500 維持
5. デプロイ後（または同等ホスト）で方針6の bytes を満たし PR/カードに数値記録。median は参考記録

## 知見
- PATCH board settings が返す items は list 500 のまま（GET board より長い description が一時的に届きうる）。board 再取得で 160 に戻る
- board 限定の wire 変更は共有スキーマを触らない
- 計測必須条件と参考指標を分ける
