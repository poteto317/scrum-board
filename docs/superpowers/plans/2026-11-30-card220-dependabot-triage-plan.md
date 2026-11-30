# カード #220: Dependabot トリアージ実装プラン

> **For agentic workers:** 設計 docs/superpowers/specs/2026-11-30-dependabot-triage-design.md に従う。コード変更は原則なし（マージと Todo 起票と設計結果節）。OpenAPI・ignore・ゲート緩和・go.mod 手修復はしない（L-974 / L-1380）。

**Goal:** 開始時点の open Dependabot を分類し、安全分を rebase マージ、メジャーは 1 Todo に切り出す。

**Design:** `docs/superpowers/specs/2026-11-30-dependabot-triage-design.md`

**知見:** L-974, L-1380, #178

### Task 1: 一覧固定と分類
- [x] `gh pr list --state open --label dependencies`（Dependabot）でスナップショットを結果節に保存
- [x] マージ可 / defer / 衝突候補に分類（設計の表どおり）

### Task 2: マージ
- [x] マージ前に CI 5 本を個別確認: deploy-guards, gitleaks, govulncheck, npm-audit-frontend, npm-audit-mcp
- [x] `gh pr merge <n> --rebase`。失敗（衝突・保護）は結果節に理由、必要なら defer Todo に番号追加
- [x] マージ済み番号を設計「結果」へ

### Task 3: defer Todo 1 件
- [x] Scrumboard project 1 に 1 件起票。PR 番号列挙 + CI 失敗は「CI 失敗」と明記（#221）
- [x] 衝突でマージできなかった PR も defer に含める（結果節にも理由）

### Task 4: 完了
- [x] 結果節完成（スナップショット・マージ・defer・衝突理由）
- [x] #220 description 更新
- [x] 開始時点一覧を照合し、すべて「マージ済み or defer 待ち」
