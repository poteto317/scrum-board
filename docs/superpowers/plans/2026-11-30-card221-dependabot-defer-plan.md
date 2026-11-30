# カード #221: Dependabot defer 実装プラン

> **For agentic workers:** 設計 `docs/superpowers/specs/2026-11-30-card221-dependabot-defer-design.md` に従う。コード変更は原則なし（マージと Todo 起票と設計結果節）。OpenAPI・ignore・ゲート緩和・go.mod 手修復・メジャー採用はしない（L-974 / L-1380 / L-1537）。

**Goal:** #185/#218 を rebase マージし、Angular / Node / mcp を Todo 3 件に切り出す。

**Design:** `docs/superpowers/specs/2026-11-30-card221-dependabot-defer-design.md`

**知見:** L-1537, L-1380, L-974, 知見 #178

### Task 1: #185 / #218 の再確認とマージ
- [x] 順序: 先に #185、次に #218。各マージの直前に再ゲートする
- [x] 再ゲート: `gh pr view <n> --json mergeable,statusCheckRollup` で MERGEABLE、かつ CI 5 本（`deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp`）が SUCCESS
- [x] `gh pr merge <n> --rebase`。失敗時は手修復せず、種別（衝突 / CI / merge エラー）と理由を控える（結果節への反映は Task 3 で一括）
- [x] 1 本目成功後も 2 本目の直前に再ゲート（main 進行で再衝突しうる）
- [x] マージ成否に関わらず Task 2 へ進む。未マージの #185/#218 は #221 上で未了とし、Task 2 の 3 Todo 本文には載せない

### Task 2: defer Todo 3 件（Scrumboard projectId=1）
- [x] Angular 21→22: #184 #186 #188 #190 #191。本文に PR 一覧・L-1380/L-1537。CI 失敗がある場合のみジョブ名（#184/#186/#190/#191: npm-audit-frontend。#188 は失敗無し→ジョブ名不要）
- [x] Node 24→26: #175 #178。本文に PR 一覧・知見 #178・L-1380/L-1537
- [x] mcp: #183 #187 #189。本文に PR 一覧・#183 の npm-audit-mcp 失敗・L-1380/L-1537
- [x] いずれも `relatedItems` に #221。列挙外・新規 open・#185/#218 は Todo 本文に入れない
- [x] Todo 起票は Task 1 の成否に依存しない。3 件以外の Todo は起票しない

### Task 3: 完了記録
- [x] Task 1 の控えを含め、結果節を設計の雛形どおり埋める（マージ済み / 失敗 / 起票 Todo 番号）
- [x] #221 description を `PATCH /api/items/{id}` で結果と同期
- [x] メジャー PR（#175 #178 #183–191）が open のままであること（`gh pr list`）
- [x] 各 Todo description を再取得し、PR 一覧・条件付きジョブ名・Node は知見 #178・L-1380/L-1537 を照合
- [x] 受け入れ 1–4 を照合
