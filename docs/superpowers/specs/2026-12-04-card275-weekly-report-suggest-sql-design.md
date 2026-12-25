# #275 週報サジェストの SQL 絞り込み — 設計

> **追記（#413、2026-12-26）:** 絞り込みの「未アーカイブ」は外した。Done の上限（30 件）でアーカイブへ移った分も、終えた週の候補に出すため。`2026-12-26-card413-done-limit-design.md` を参照。

## 背景

変更前の MySQL は `ListLivingItems`（`cardFields` 全文＋`attachLabels`）で全 living を読み、アプリで Done/Close・`itemDoneInWeek`・`itemTouchedByUser`・`CanView` を適用していた。

## 決めたこと

1. **MySQL**: Done/Close（`isFinishedColumnName` と同値の BINARY 名。`archive.go` と同様、列名変更時は SQL も揃える）・`done_at` 週範囲・未削除未アーカイブで SQL 絞り込み。必要列のみ。description/solution/labels は読まない。残候補に `itemTouchedByUser` と `CanView`。**読込規模は「当週 done 済み Finished 列」に比例**し、living 全件数には比例しない（カード完了条件の「線形爆発」を SQL 側で固定）。
2. **memory**: テスト用。ListLivingItems 後に同等フィルタ→共通ヘルパ。memory 性能は非ゴール。
3. ACL は絞り込み後 id。並び done_at/number 降順、上限 `weeklyReportSuggestionsMax`。
4. 非ゴール: FE、件数変更、全文インデックス、memory 性能。

## 受け入れ

- MySQL が `ListLivingItems`/`cardFields` 全文に依存しない（専用 SELECT）。
- 読込が living 全件ではなく当週 done Finished 候補に限定されることを設計＋コードで固定（DSN 無し環境はハンドラ/memory テスト＋本節の説明）。
- 既存意味（完了週・itemTouchedByUser・ACL・並び・上限）を `WeeklyReport` 系テストで維持。
