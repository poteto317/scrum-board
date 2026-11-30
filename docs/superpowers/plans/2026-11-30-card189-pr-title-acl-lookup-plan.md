# 実装プラン: PR タイトル権限の URL 逆引き（#189）

設計: `docs/superpowers/specs/2026-11-30-card189-pr-title-acl-lookup-design.md`

知見: L-1034, L-1118, L-1512

## タスク

1. [ ] 索引: `item_pr_links(pr_url)`、`item_history(evidence_url(768))` を既存 DDL/migrate パターンで追加（有無確認）。
2. [ ] `model.go` の `Repository` に `UserCanResolvePRURLs` を追加。MySQL: **UNION ALL**（links + history）`IN`（≤50 → プレースホルダ ≤100）→ **rows.Close** → item_id 重複排除・昇順 → 候補 id を **`relatedPeerBatchSize`(200) でチャンク**し、各チャンクで **(b) ACL 列一括 SELECT** + **(c) `ListACLEntriesForItems`**（関数自体は一発 IN のまま）。**`GetItem` 禁止**。単数は 1 要素ラッパ。
3. [ ] `memoryRepo`（試験用契約合わせ）: PRURLs + fixture の evidence_url を逆引き。バッチ API。
4. [ ] `batchPRTitles`: Trim/`validPRURL`。**不正・空は titles に入れず continue**。valid だけ `UserCanResolvePRURLs` 1 回。**false のみ**フォールバック題名。true のみ GitHub。
5. [ ] 試験（主に `pr_title_access_test.go` + handler 試験）:
   - count wrapper: `UserCanResolvePRURLs`≥1、`GetItem`=0、**全 items 走査相当=0**
   - プレースホルダ ≤100
   - 未リンク → GitHub 無し（既存）
   - **evidence_url のみ**紐付けでも許可
   - 複数 item any-CanView
   - L-1034 既存ネガ／上限の退行
6. [ ] `go test` 該当パッケージを通す。

## 受け入れ

- 権限 SQL が URL 数に比例して items を全走査しない
- batch 1 回あたり lookup+ACL は定数ラウンド
- GetItem 全文が権限経路に無い

## やらない

- GitHub キャッシュ変更
- フロント / 履歴ページング
