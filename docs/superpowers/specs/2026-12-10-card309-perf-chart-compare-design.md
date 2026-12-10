# #309 `/perf` 推移グラフ・比較 UI

- 親: #299（スコープ外として起票）
- 日付: 2026-12-10

## 背景

`/perf` は一覧と samples 展開のみ。週次計測の傾向比較がしづらい。カバレッジ `/coverage` の推移チャートと同型の閲覧 UX を足す（SVG・純関数分割は同型。Y 軸の意味は medianMs 用に別定義）。

## 決めたこと（推奨採用）

| 項目 | 決定 |
| --- | --- |
| 推移 Y 値 | ランの samples の `medianMs` 平均を **`Math.round`（整数）**。path フィルタ UI は作らない |
| Y スケール | **0‥点の最大値**（最大が 0 なら 1 として割る）。percent の 0–100 クランプは流用しない |
| 整列 | `createdAt` 昇順、同時刻は **`id` 昇順**（coverage-chart と同じ） |
| グラフ | 純関数 SVG。0 件 → model `null`。1 点は点のみ。2 点以上で polyline |
| 表示ゲート | **loading / error / activeId==null / items.length===0 ではグラフも比較も出さない**（L-002。切替中に旧 items が残っても loading 中は隠す） |
| 比較 | 一覧行チェックで **最大 2 件**。2 件揃ったら比較表をグラフの下・テーブルの上に表示 |
| A/B | **古い方（createdAt、同時刻は id 小）を A、新しい方を B**。Δ = B − A（ms）。選択順ではない |
| 比較キー | `path` + `method`（method 省略・空は `''`）。欠測は **キー単位**で「—」（path 欠落と書かない） |
| ラン内重複キー | 同一 path+method が複数なら **先勝ち（配列先頭）** |
| 比較列 | path / method / A medianMs / B medianMs / Δ。p95 等は出さない |
| 3 件目 | 未選択のチェックは **disabled**（クリック不可）。aria「比較は2件まで」 |
| 削除 | **当該 id だけ**選択から外す。`remove` の **世代一致の next 内**で行う（L-040） |
| プロジェクト切替 | `selectedIds` を **全クリア**（expanded と同様）。世代ガードは既存 reload のまま |
| API | 変更なし |
| 配置 | グラフ → 比較（2 選択時）→ テーブル。チェック列追加に合わせ展開行 `colspan` を更新 |

## 非目標

- path 別系列の複数線・凡例・p95 グラフ
- 3 件以上の比較・ベースライン固定
- バックエンド集計 API・GitHub Actions

## 受け入れ

- ready かつ記録ありで推移グラフが見える（loading/error では出ない）
- 2 ラン選択で path+method 揃えの median 比較（A=古い、Δ=B−A）
- 選択は最大 2、削除は当該のみ解除、切替で全クリア
- FE 単体テスト（chart / compare 純関数、ページの選択・aria・colspan）
- 既存一覧・展開・削除が壊れない

## 知見

- coverage-chart と同型の純関数分割（Y スケールは median 用）
- L-002: loading/error/empty とグラフ表示の分離
- L-040: 切替・削除の世代ガード（選択解除は成功 next 内）
