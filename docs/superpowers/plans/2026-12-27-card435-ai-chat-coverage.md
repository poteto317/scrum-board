# カード #435　AIチャットのテスト追加計画

## 制約と確認点

テストと文書だけを変更する。L-1191 に沿い、メモリ実装で代用せず、mysqlTestDB(t, "") が初期化する専用DBで順次実行する。DB未指定時のスキップと実行成功を区別する。

## 作業単位

1. backend/internal/kanban/ai_chat_integration_test.go に履歴テストを追加する。別カードを先に保存し、対象の100往復で200件を確認する。同一時刻を作り、101往復目の前後で残るID、役割、本文、トークン値とNULL、別カードの履歴を比較する。ClearAIMessages 後は対象だけ空となることを確認する。
2. 同ファイルで回答の INSERT だけを拒否する一時トリガーを使う。失敗原因を確認し、削除予定の先頭を含む全200件を前後比較する。トリガーは後始末する。
3. backend/internal/kanban/ai_usage_integration_test.go で利用量行を削除し、ゼロ、初回挿入、上限設定、加算、負値拒否、解除の各段階を GetAIUsage で照合する。
4. backend で go test ./internal/kanban -run 'TestMySQLItemAI|TestMySQLAIUsage' -count=1 -v -covermode=set -coverprofile=追加分.out を専用DBで実行し、追加ケースのカバレッジを取得する。変更前の全体と追加分の同一ソースの文を重複なく集計する。go test ./...、go vet ./...、go build ./...、gofmt を確認し、最新 main へのリベース後に scripts/security-checks.sh を通す。
一覧と削除の両方で時刻優先を確かめるため、2往復目の時刻を1往復目より古くし、各往復内の2行は同時刻にする。別カードはさらに古くする。

## 検証結果

Go の set モードで、DB なしの全テストと、専用 MySQL で実行した次の既存テストの実行済み文を重複なく数えた。比較する両側で、アーカイブ検証に渡す時刻を保存先の DATETIME(6) と同じマイクロ秒精度に揃えた。

- TestHardDeleteItemRemovesAIMessagesMySQL
- TestMySQLArchiveDoneItemsIsIdempotentAndRestoreResetsDoneTime
- TestRepositoryNullColumnsBecomePointers

この組み合わせに TestMySQLItemAIHistory と TestMySQLAIUsage を追加すると、ai_chat.go は 59/103 文（57.3%）から 90/103 文（87.4%）になった。比較対象のテストでは未実行だった ListAIMessages は 9/11 文、scanAIMessage は 11/12 文、AddAIUsage は 3/4 文を実行した。これらの数値は対象ファイルの比較であり、MySQL を使う全テストの集計とは区別する。
