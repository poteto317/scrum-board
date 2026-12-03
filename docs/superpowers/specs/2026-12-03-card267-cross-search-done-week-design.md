# カード #267 横断検索で「今週Doneになったアイテム」の質問が失敗する 設計

## 背景

横断検索オンで「今週Doneになったアイテムは？」と聞くと回答が失敗する。期待は、閲覧できる全プロジェクトを対象に、今週 Done になったアイテムをプロジェクト名と #番号付きで一覧できること。

## 現状と原因

- `search_items` の日付絞り込みは `dueFrom` / `dueTo`（期限・Asia/Tokyo）だけ。`done_at`（完了列へ入った時刻）の範囲はない。
- システムプロンプトは「今日の日付（Asia/Tokyo）」だけを渡し、週の境界や `done_at` の使い方を書いていない。
- モデルは「今週 Done」に対し `status: Done` だけ（または誤って `dueFrom`/`dueTo`）で広く検索しがち。横断では Done が窓（11〜21 件）を超えやすく、#265 の `matchCount` があっても「今週」で絞れず、ページングや COUNT で時間がかかり #240 系のツールタイムアウト（失敗）になりうる。
- 検索結果の各行に `doneAt` が無く、`updatedAt` だけでは「今週 Done」を後から確定できない。
- 週報 API は `done_at` と UTC 日曜始まりを使うが、AI チャットの検索とは別経路。

**最有力原因:** 「今週 Done」に必要な `done_at` 範囲フィルタがツールに無い → 横断＋広い Done 検索 → タイムアウト／誤答。

## カードを閉じる条件

1. `search_items` で `doneFrom` / `doneTo`（YYYY-MM-DD・Asia/Tokyo）により `done_at` で絞れる。
2. 絞り込みは一覧（`Search*`）と件数（`CountItemSearch`）で同じ条件（`itemSearchFromWhere` 経由。L-1495）。
3. 結果の各アイテムに `doneAt`（Asia/Tokyo の日時文字列。無いときは JSON `null`。既存の `dueAt` と同じく `omitempty` は付けない）を出す。
4. ツール説明とシステムプロンプトで、「今週 Done」は `doneFrom`/`doneTo` を使い、週は Asia/Tokyo・月曜始まりで今日まで、とモデルに伝える。
5. 横断・単一のどちらでも同じパラメータが使える。閲覧判定・ゴミ箱除外・アーカイブ含むは既存の検索と同じ。
6. 画面・週報 API・列定義は変えない。
7. カード修了の代表シナリオは **`status: Done` + 今週の `doneFrom`/`doneTo`（Asia/Tokyo・月曜〜今日）** で、横断検索でも一覧と `matchCount` が得られること（Close 混在は必須にしない。プロンプトで Done 列だけなら `status: Done`）。

## アプローチ比較

| | 案 | 利点 | 欠点 |
|---|---|---|---|
| A（推奨） | `dueFrom`/`dueTo` と同じく `doneFrom`/`doneTo` を追加。週の計算はプロンプトでモデルに任せる | 既存パターンと対称。任意期間にも使える。専用ツール不要 | モデルが週を誤計算する余地（プロンプトで月曜始まりを明示） |
| B | `doneThisWeek: true` 専用フラグ | モデルが間違えにくい | 「先週」「今月」に弱い。サーバに週定義を埋め込む |
| C | 週次 Done 専用ツール | 用途が明確 | ツール増・横断説明の重複。YAGNI |

**採用: A。**

## 決めたこと

### 週の定義（プロンプト）

- **Asia/Tokyo**。
- **今週 = その週の月曜 0:00（含）〜 今日（含）**。`doneFrom` に今週月曜の YYYY-MM-DD、`doneTo` に今日の YYYY-MM-DD。
- 週報 UI の日曜始まり（UTC）とは揃えない（チャットの「今週」は業務の月曜始まりを優先。差分は設計書に残す）。
- サーバは週を計算しない。日付パースは既存の `parseTokyoDate`／`dueTo` と同じ「その日を含む」（`to` は翌日 0:00 排他）。

### 検索条件

- `ItemSearch` に `DoneFrom` / `DoneTo *time.Time` を追加。
- `itemSearchFromWhere` で `c.done_at>=?` / `c.done_at<?`（UTC に揃えて渡す。due と同じ）。`done_at IS NULL` はどちらにも一致しない。
- **memory も同じ規則。** `memoryRepo.matchingCards`（およびそこ経由の `CountItemSearch`）に `DoneFrom`/`DoneTo` を due と同型で足す。一覧と件数で条件が割れないこと（#265 / L-1495 と同趣旨。MySQL は `itemSearchFromWhere` 一本、memory は `matchingCards` 一本）。
- `status` は任意。プロンプトでは「今週 Done」では通常 `status: Done` を併用してよいが、必須にしない（Close も `done_at` を持つため、列を指定しないと Close も出る。プロンプトで「Done 列だけなら status: Done」と書く）。
- 入力パースは **due 側は触らず**、同型の `parseSearchDoneRange` を新規追加する（共通化リファクタはしない。日付形式エラーは既存の `toolErrDateFormat`）。

### 結果

- `searchItemOut` に `DoneAt *string`（JSON `doneAt`、タグは `dueAt` と同様に `omitempty` なし）。`tokyoTimePtr(it.DoneAt)`。無いときは `null`。
- `matchCount` / `total` / `truncated` / ページングは変えない。`done_*` で絞れば横断でも窓に収まりやすくなる。

### プロンプト・ツール説明

- `search_items` の properties に `doneFrom` / `doneTo` を追加（文言は due に揃え、「完了日時（Done/Close に入った時刻）がこの日以降／以前」）。
- システムプロンプトに 1〜2 行: 「今週（または期間で）完了したアイテム」は `doneFrom`/`doneTo`。今週は Asia/Tokyo の月曜〜今日。件数は `matchCount`。根拠にプロジェクト名と #番号と必要なら `doneAt`。

### 知見

- L-1495 / #265: 一覧と COUNT は同一の `itemSearchFromWhere`。
- L-1602 / L-1603: 取得窓・横断の comment 省略は触らない。絞り込み追加のみ。

## 範囲外

- 週報 API の週境界を月曜に揃えること。
- `sort: done` の追加。
- 履歴フォールバック（`latestFinishedTransitionAt`）を検索に使うこと（現行は `items.done_at` のみ）。
- 実機の有料 AI 呼び出しでの確認（テストで固定）。

## テスト

- パース: 妥当な `doneFrom`/`doneTo`、不正形式、片側のみ。
- MySQL / memory: `DoneFrom`/`DoneTo` が一覧件数と `CountItemSearch` で一致。範囲外・`done_at` null を除外。横断（projectID 0）でも同様。
- **代表シナリオ:** `status: Done` + 今週相当の `doneFrom`/`doneTo` で、範囲内 Done のみ返り Close や範囲外 Done が混ざらない（ツールまたは repo の結合テスト）。
- ツール結果 JSON に `doneAt`。未知 status のときは従来どおり検索しない。
- プロンプト／ツール schema に `doneFrom`/`doneTo` と「月曜〜今日」の文言が含まれる。
- 変異: WHERE の done 条件を外す・結果から `doneAt` を落とすとテストが赤。

## 影響範囲

- `backend/internal/kanban` の検索・ツール・プロンプト・memoryRepo。OpenAPI に AI ツール schema が載っていれば追随。画面なし。
