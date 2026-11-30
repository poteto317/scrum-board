# 設計: PR タイトル権限確認の URL 逆引き（カード #189）

## 背景

`POST /api/pr-titles` は URL ごとに `UserCanResolvePRURL` を呼ぶ。現行 MySQL 実装は `items` の生存行を走査し、各行で `item_pr_links` / `item_history` への `EXISTS` を評価する。どちらの URL 列にも逆引き索引が無い。履歴画面は最大 100 URL を 2 バッチに分けうる。

ACL は既に `ListACLEntriesForItems` を使うが、一致した各 `item_id` で **`GetItem`（説明全文付き）** も読んでおり、そこが余分。今回の軽量化は (1) items 全行走査の廃止 (2) `GetItem` 全文の廃止。

## 完了条件

- 権限確認の DB ラウンドが URL 件数に比例しない（lookup 用 SQL はバッチあたり定数回、ACL もまとめて）
- `items` 全行走査をしない（URL 側から引く）

## 決めたこと（推奨案を採用）

| 事項 | 決定 |
| --- | --- |
| 索引 | `item_pr_links(pr_url)` に索引（ascii_bin）。`item_history(evidence_url)` は utf8mb4 想定のため **プレフィックス索引**（768）。起動時 DDL / 既存 migrate の有無確認パターンに合わせる |
| クエリ形 | URL 集合を `IN (...)` で。`item_pr_links` と `item_history` を **UNION ALL** して `(url, item_id)` を得て、生存 `items` と JOIN。プレースホルダは両枝で最大 50+50=100（L-1118 内） |
| DB ラウンド | 1 HTTP バッチあたり: (a) **UNION ALL** 1 文を **rows.Close 後**に (b)(c)。親結果を開いたまま次クエリはしない（L-1118）。URL ループの N 回 SELECT は禁止 |
| 候補 id | **重複排除・昇順**の後、**`relatedPeerBatchSize`(200) でチャンク**して各チャンクで ACL 列 SELECT + `ListACLEntriesForItems`（後者は現状どおり一発 IN） |
| API | **`UserCanResolvePRURLs(ctx, user, urls []string) (map[string]bool, error)`**。戻りは **valid URL だけ**キー（true/false）。**空・不正は handler が titles に載せず continue**（フォールバック題名も出さない）。不許可の valid URL だけフォールバック題名。単数は 1 要素ラッパ |
| 複数 item | 1 URL が複数 item に付く場合、**いずれか 1 件でも `CanView` なら許可**（現行と同じ） |
| ACL | 候補 id の view/edit/created_by は説明なし SELECT。**`GetItem` 全文は使わない** |
| memoryRepo | **試験用の契約合わせ**（本番の新機能ではない）。`PRURLs` に加え、テスト fixture の **history evidence_url** も逆引き対象にし MySQL と揃える |
| 上限 | `maxPRTitleBatch`=50 維持 |
| 範囲外 | GitHub 並列・キャッシュ・**失敗ネガキャッシュとエントリ上限**（L-1034 既存挙動は変えない／既存試験で退行検知）。フロント、履歴ページング |

## 振る舞い

1. handler: Trim / `validPRURL`（空・不正は **titles に載せず continue**）
2. `UserCanResolvePRURLs` 1 回（valid のみ）
3. UNION ALL + 生存 items → URL→[]item_id（複数可）
4. ACL 一括（チャンク）→ いずれか CanView なら true
5. true の URL だけ GitHub 並列解決。false はフォールバック題名

## やること

1. 索引 DDL
2. `UserCanResolvePRURLs` + 単数ラッパ、memoryRepo（PRURLs + evidence）
3. `batchPRTitles` をバッチ API に切替、`GetItem` 全文を権限経路から除去
4. 試験:
   - count wrapper: `UserCanResolvePRURLs` ≥1、全 items 走査・`GetItem` =0（L-1512）
   - 未リンクは GitHub 無し（既存）
   - 複数 item の any-CanView
   - IN バッチ（プレースホルダ ≤100）
   - L-1034 既存: 権限失敗・未リンクのネガ／上限まわりは既存試験で退行検知（今回変更しない）

## 知見

- L-1034: GitHub 前の権限は維持（ネガキャッシュ等は範囲外・既存試験）
- L-1118: IN ≤100、親結果 close 後に ACL、候補 id の重複排除・昇順・チャンク
- L-1512: 重い旧経路 0 回＋軽量 API ≥1 を spy

## 触るファイル（見込み）

- `pr_title_access.go` / `model.go` / `handler.go`
- `pr_link.go` / `history_migration.go`（索引）
- `handler_test.go` / `pr_title_handler_test.go` / access 試験
