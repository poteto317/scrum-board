# #275 週報サジェスト SQL — プラン
**Design:** docs/superpowers/specs/2026-12-04-card275-weekly-report-suggest-sql-design.md
**Goal:** 週報サジェストが living 全文走査しない（読込は当週 done Finished に比例）。
**Files:** weekly_report_repo.go, weekly_report_memory_test.go, 設計/プラン
## Task 1
- [x] MySQL 専用 SELECT（Done/Close + done_at 週）
- [x] buildWeeklyReportSuggestions 共有
- [x] memory 同等フィルタ
## 検証
- go test -run WeeklyReport
- 設計受け入れの「読込規模」説明でカード完了条件を固定（DSN 無し）
