# #48 AIクレジット残量の取得方式 — 方針決定

- カード: [#48](https://scrum-board-ajs5phscdq-an.a.run.app/items/48?project=1)
- 親: #25 / 関連実装: #47 MVP、#50 usage 累計、#51 credits API、#54 設定 UI
- 日付: 2026-12-10（調査自体は 2026-11-21 に確定済み。本設計はカード完了条件の文書化）

## 背景

設定ページで「残りどれくらいか」を見せるために、Anthropic 側の残高取得か、アプリ内集計かを決める調査カード。

## 調べたこと（要約）

| 案 | 内容 | 採否 |
| --- | --- | --- |
| A. Anthropic Admin / Usage and Cost API | 組織の使用量・費用を公式 API で取る。専用 Admin キーと権限が必要。アプリのユーザー向け「残りクレジット」とは粒度・契約が違う | **不採用** |
| B. アプリ側集計＋任意上限 | `ai_usage` にトークン累計を記録。管理者が決めた `limitTokens` から差し引いた `remainingTokens` を `GET /api/ai/credits` で返す | **採用** |

## 決めたこと

1. **Anthropic の組織残高 API は使わない。** キー種・権限・課金確定値とのズレ・運用複雑さのため。コンソールの月額上限は docs／運用手順に任せ、アプリから呼ばない（#58 ai-call-limits と同方針）。
2. **残量はアプリ内上限からの残り。** `usedTokens` は usage 累計の input+output 系。`remainingTokens = max(0, limitTokens - usedTokens)`。上限未設定は `unlimited: true` で AI を止めない。
3. **精度:** プロバイダ報告トークンの概算。応答に `approximate: true`。課金確定値は出さない。
4. **取得失敗:** credits 取得失敗時のチャットは fail-open（バナーなし・送信可。#52）。本カードで新 UI は作らない。設定画面の失敗表示は既存に従う。

### 参照（残量方式の決定範囲外・既存カード）

- 利用量加算は成功時に限らない（#92 / `applyAIUsageAfterCall`）。
- cache creation/read の input 合算はプロジェクトチャットのツール経路のみ（#183）。

## 後続との対応

| 後続 | 内容 | 本方針との整合 |
| --- | --- | --- |
| #50 | `ai_usage` 累計 | 記録面 |
| #51 | `GET/PUT /api/ai/credits` | 上限と残量 API |
| #54 | 設定ページの残量表示 | 表示面 |
| #58 | レート制限・コンソール運用 docs | Admin API 非使用を維持 |

## 非目標（本カード）

- 新 API・UI・DB 変更（既に後続で実装済み）
- Anthropic Admin 連携の再検討
- 後続実装との不一致を本カードでコード修正すること（見つかったら記録し後続へ）

## 受け入れ

- 採用方式（B）と不採用理由（A）が本設計に書かれている
- 後続 #50 / #51 / #54 / #58 が本方針（残量式・unlimited・approximate・Admin 非使用）と矛盾しないことを読み取り確認する
- カードの `description`（追記）と `solution`（決めたこと）に同じ結論を残す
