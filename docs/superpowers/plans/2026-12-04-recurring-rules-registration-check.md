# Plan: #270 繰り返しルール登録確認

設計: `docs/superpowers/specs/2026-12-04-recurring-rules-register-design.md`

## Goal

設計「対象ルール」表の 3 name（依存点検・速度計測・カバレッジ）が本番（active project 1）に正しい内容で存在する。欠けたら POST。コード変更なし。

## Tasks

- [x] 1. `GET /api/board` で `activeProjectId=1` を確認し `GET /api/recurring-rules`
- [x] 2. 設計表の 3 name で照合（cron/title/tz/enabled/columnId/projectId）
- [x] 3. 既存「パフォーマンスの改善」「セキュリティの改善」「リファクタリング」が残り未変更
- [x] 4. 欠落なしのため POST 不要（不一致なし）。欠落時は設計の POST 例で作成する
- [ ] 5. docs PR（設計・プラン）
- [ ] 6. （dev-flow）カード Done → digest → lessons-push（設計受け入れ基準は結果に合わせて [x]）

## 実施状況

- 2026-12-04:
  - activeProjectId=1（一覧の全ルール projectId=1）
  - 対象 3 ルール: cron/title/timezone=Asia/Tokyo/enabled=true/columnId=1/projectId=1 すべて一致
    - 毎週土曜：依存ライブラリとセキュリティ設定の点検 — `0 9 * * 6`
    - 毎週土曜：画面表示と API の速度計測 — `0 9 * * 6`
    - 毎週日曜：テストカバレッジの確認 — `0 9 * * 0`
  - 既存 3 ルール（パフォーマンスの改善 / セキュリティの改善 / リファクタリング）が一覧に残存。POST/PATCH/DELETE なし

## 非タスク

- PATCH による内容修正、アプリコード、Scheduler ensure
