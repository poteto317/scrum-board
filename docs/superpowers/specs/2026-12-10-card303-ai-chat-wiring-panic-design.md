# 設計: #303 プロジェクトAIチャット統合テストの panic 解消

## 背景

週次カバレッジ点検 #300 で `go test ./... -coverprofile=coverage.out` が `cmd/server` の `TestWithAKeyTheProjectChatUsesToolsThroughTheRealChatter` で nil ポインタ panic し、`cmd/server` の計測結果が欠落する。スタック上の入口は `wiring.go` の `TimeoutHandler` だが、これは内側 panic の再送出である。

## 根本原因

`postProjectAIChat` が必ず呼ぶ `AssertProjectAIChatImagesPending`（およびモデル入力ロード時の `ListProjectAIChatImagesByMessageIDs`）を、`cmd/server` のテスト用 stub が未実装のままにしている。`smallRepo` は nil の `kanban.Repository` を埋め込んでいるため、未オーバーライドのメソッド呼び出しが nil 逆参照になる。`projectChatRepo` などは `smallRepo` を埋め込むため、未実装は子孫テストにも波及する。

`ProjectChatRequestTimeout`（50s）や `withRouteTimeouts` の配線自体は正常。TimeoutHandler の duration が 0/負であることは本件の原因ではない。

## 受け入れ条件

1. panic の発生箇所と条件を特定し、外部サービスに依存せず該当テストが通る。
2. 実 chatter にツールが渡ることと会話が保存されることの既存検証を維持する。
3. `go test ./... -count=1 -coverprofile=coverage.out` が成功し、`cmd/server` の計測結果を含む。

## 方針（決めたこと）

- **主修正はテスト側スタブ**。置き場所は **`smallRepo` のみ**（埋め込み経由で `projectChatRepo` / `toolChatRepo` などにも効く）。
  - `AssertProjectAIChatImagesPending(...) error` → `nil`（画像なし経路向けの pure no-op。`memoryRepo` の pending 検証は移植しない）
  - `ListProjectAIChatImagesByMessageIDs(...) (map[int64][]kanban.ChatImage, error)` → 空マップ
- 本番の `withRouteTimeouts` / TimeoutHandler への防御コードは入れない（本件では効かず、誤診を固定する）。
- Anthropic 実 API には依存しない（既存どおり `option.WithBaseURL` の偽サーバ）。
- 同パターンで落ちる隣接テスト（例: `TestProjectChatFailingAfterAToolCallStillRecordsUsage`）も同じスタブで通す。
- `TestWithAKey…` のツール件数 assert が旧「5 件」のままなら、現行の `projectChatTools(false)`（読み2・提案3・繰り返し4）に合わせて更新する。検証の意図（実 chatter に全ツールが渡る）は維持する。

## 対象外

- AI チャット本番ロジックの振る舞い変更
- Repository インタフェースの再設計
- カバレッジ数値そのものの改善目標

## 知見

- Repository 変更時は `wiring_test` の埋め込み stub を追従する（既存設計メモ card149 系）
- スタックが TimeoutHandler で止まっても、内側 handler の panic 再送出を疑う
