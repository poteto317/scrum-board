# カード #221: Dependabot defer 対応設計

## 背景

#220 で後回しにした Dependabot PR。衝突していた Go パッチは MERGEABLE／CI 緑に戻り本カードでマージする。Angular 22・mcp はフレームワーク／ツールチェーンメジャーで一部 CI 失敗。Node 26 はランタイムメジャー（CI 緑でも知見 #178: スキャン済みではない）。

## 決めたこと（推奨案採用）

### スコープ境界

| やること | やらない（範囲外） |
|--|--|
| 本設計書記載の #185 mysql / #218 storage を CI 緑確認のうえ `gh pr merge --rebase` | Angular 21→22 の一括採用・緑化 |
| マージ結果を本設計の結果節と #221 description に残す | Node 24→26 のランタイム採用 |
| 残メジャーを **群ごとに Todo 3 件**へ切り出し（本カードから related）。対象 PR は本設計の表に列挙したもののみ | mcp TS7 / vitest5 / @types/node26 の採用 |
| | 週次で後から増えた open Dependabot／列挙外メジャーを本カードや 3 Todo に足す（別回） |
| | OpenAPI 同期、npm audit ignore、CI ゲート緩和（L-974 / L-1380） |
| | CI 失敗 PR のアプリ側コード修正での緑化（L-1380） |
| | go.mod 手修復での衝突押し通し（L-1537） |

### 本カードでマージする条件（すべて必須）

対象の正本は **本設計書**（#221 description は実施後に同期する）。

1. 対象は **#185 / #218 のみ**（他の open は本カードのマージ対象外）
2. CI 5 本 SUCCESS: `deploy-guards`, `gitleaks`, `govulncheck`, `npm-audit-frontend`, `npm-audit-mcp`（出所: secret-scan / dependency-vuln）
3. `mergeable` が MERGEABLE

失敗時の扱い（いずれも go.mod 手修復はしない。L-1537）:

| 失敗種別 | 結果節に書くこと | 次の扱い |
|--|--|--|
| 再衝突 / mergeable≠MERGEABLE | PR 番号・衝突である旨 | #221 上で未了のまま残す（メジャー Todo には戻さない） |
| CI 未 SUCCESS | 失敗ジョブ名 | 同上・本カードでは緑化しない |
| `gh pr merge` が衝突以外で失敗 | エラー要約 | 同上 |

### 後続 Todo（本カードではマージしない）

各 Todo の description 必須: 当該群の PR 番号一覧、CI 失敗がある場合はそのジョブ名（起票直前に statusCheckRollup を再確認）、Node 群は知見 #178（CI 緑≠イメージスキャン）、L-1380 / L-1537 を明記。

| Todo | PR | 理由 |
|--|--|--|
| Angular 21→22 一括 | #184 #186 #188 #190 #191 | フレームワークメジャー。184/186/190/191 は npm-audit-frontend 失敗 |
| Node 24→26 | #175 #178（Node 昇格 PR） | ランタイムメジャー（CI 緑でも破壊的。知見 #178: CI緑≠スキャン済み） |
| mcp ツールチェーン | #183 #187 #189 | TS7（npm-audit-mcp 失敗）/ vitest5 / @types/node26 |

### 手順

1. #185 / #218 の CI・mergeable を再確認
2. 各々 `gh pr merge <n> --rebase`
3. 失敗時は上表どおり結果節へ（手修復しない）
4. 上記 3 Todo を project 1 に起票（related: #221）
5. #221 description と結果節を更新

## 受け入れ

1. #185 と #218 がマージ済み、または失敗種別と理由が結果に記録されている
2. Angular / Node / mcp の 3 Todo が起票済み（#185/#218 のマージ成否にかかわらず）
3. 本カードではメジャー PR をマージしていない
4. #221 description が結果と同期している

## 知見

| ID | 守ること |
|--|--|
| L-1537 | 衝突を本カードの go.mod 手修復で押し通さない |
| L-1380 | ignore・ゲート緩和・アプリ側コード修正で CI を緑化しない |
| L-974 | OpenAPI を触らない |
| 知見 #178 | Docker / Node の CI 緑 ≠ イメージスキャン済み（Node 昇格 PR #178 とは別） |

## 結果（完了スナップショット・2026-11-30）

### マージ済み
- #185 github.com/go-sql-driver/mysql 1.10.1→1.10.2
- #218 cloud.google.com/go/storage 1.71.0→1.71.1

### 失敗（種別・理由）
なし（成功時は「なし」。失敗時は衝突 / CI 未 SUCCESS / merge エラーの種別と理由を書く）

### 起票した Todo
- #222 Angular 21→22 — https://scrum-board-ajs5phscdq-an.a.run.app/items/222?project=1
- #223 Node 24→26 — https://scrum-board-ajs5phscdq-an.a.run.app/items/223?project=1
- #224 mcp ツールチェーン — https://scrum-board-ajs5phscdq-an.a.run.app/items/224?project=1
