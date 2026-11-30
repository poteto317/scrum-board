# Dependabot 依存更新 PR の確認・マージ設計

## 背景

カード #220。開いている Dependabot PR を確認し、問題なければマージする。#215 で backend Dockerfile も監視対象になった。

## 決めたこと（推奨案採用・仕様レビュー反映）

### スコープ境界

| やること | やらない（範囲外） |
|--|--|
| トリアージ開始時点の open dependencies PR の分類・マージ・defer Todo 1 件 | OpenAPI 同期、go.mod 手修復、npm audit ignore、CI ゲート緩和 |
| CI 緑のマージ可カテゴリを `--rebase` マージ | イメージ脆弱性スキャンの新設（#178: docker は Dependabot のみ） |
| defer 群を 1 Todo に起票 | CI 失敗 PR のアプリ側コード修正で緑化 |

### マージ条件（すべて必須）

1. CI がすべて SUCCESS: `deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp`（出所: `.github/workflows` の secret-scan / dependency-vuln 等）
2. 下記いずれかのカテゴリに入る

| カテゴリ | 例 | 備考 |
|--|--|--|
| Go パッチ／マイナー | storage 1.71.0→1.71.1、mysql 1.10.1→1.10.2、anthropic-sdk 2.9→2.15 | メジャー（左端数字）は defer |
| Docker（今回明示許可） | alpine 3.23→3.24、golang 1.26-alpine→1.27-alpine、nginx 1.28→1.31 | Node メジャーは defer。CI 緑≠スキャン済み（#178） |
| GitHub Actions | setup-go / setup-node / checkout / gitleaks-action | Actions はメジャーピンでも CI 緑ならマージ可 |

### 後続 Todo に切り出す（本カードではマージしない）

**Todo は 1 件にまとめる。** 対象は **トリアージ開始時点に open だった** PR のみ（週次で後から増えたものは対象外＝別回の #220 相当）。

| 群 | PR 例 | 理由 |
|--|--|--|
| Angular 21→22 | #184 #186 #188 #190 #191 など | フレームワークメジャー。一部 CI 失敗 |
| Node 24→26 | #175 #178 | ランタイムメジャー |
| mcp ツールチェーン | #183 TS7、#187 vitest5、#189 @types/node26 | メジャー／破壊的 |

列挙外の gomod/npm メジャーも defer。CI 失敗も同 Todo に「CI 失敗」と書く（L-1380: 本カードでゲート緩和や ignore はしない）。

### 手順

1. 開始時点の open 一覧を固定して分類
2. マージ可は `gh pr merge <n> --rebase`
3. 衝突は結果節に理由。defer Todo へ

### 成果物

- 「結果」節にマージ済み／defer／衝突
- Scrumboard defer Todo 1 件
- #220 description 要約

## 受け入れ

1. 開始時点のマージ可 PR がマージ済み（衝突は理由記録）
2. defer 群は Todo 1 件
3. 開始時点の open が「マージ済み or defer 待ち」に整理されている（以降の新規 Dependabot は対象外）

## 知見

| ID | 守ること |
|--|--|
| L-974 | 本カードで OpenAPI を触らない |
| L-1380 / #178 | CI 緑化のための ignore・ゲート緩和・手修復はしない。Docker はスキャナ無し前提 |

## 結果（実装後に追記）

スナップショット時点 open: 22 件（2026-11-30）

### マージ済み（10）
- #105 gitleaks-action
- #106 actions/checkout
- #176 actions/setup-node
- #177 nginx frontend
- #179 actions/setup-go
- #180 nginx deploy
- #181 golang deploy
- #182 anthropic-sdk-go
- #216 golang backend
- #217 alpine backend

### 衝突で未マージ → defer（2）
- #185 mysql 1.10.1→1.10.2 — `Pull Request has merge conflicts`
- #218 storage 1.71.0→1.71.1 — `Pull Request has merge conflicts`

### defer（メジャー・CI 失敗・衝突）→ Todo #221
https://scrum-board-ajs5phscdq-an.a.run.app/items/221?project=1

- Angular22: #184 #186 #188 #190 #191（うち CI 失敗: 184,186,190,191）
- Node26: #175 #178
- mcp: #183 TS7（CI失敗）/ #187 vitest5 / #189 @types/node26
- 衝突: #185 #218

開始時点 22 件はすべて「マージ済み or #221 defer 待ち」。
