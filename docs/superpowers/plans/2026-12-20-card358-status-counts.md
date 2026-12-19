# #358 実装計画

各手順はテストを先に変更して失敗を確認し、実装後に再実行する。責務ごとに対応テストとまとめてコミットし、文書は別にする。

1. backend/internal/kanban の todo_count_test.go で3列、欠損、閲覧制限、対象外を検証。list_filter.go の列解決を共通化し、model.go と todo_count.go に count、doing、review を返す集計を実装。go test ./internal/kanban -run TestTodoCount と隔離MySQLで確認。
2. frontend/src/app の status-counts.ts に共通の表示変換（todo, doing, review の数値から正の項目だけ）を追加。todo-count.ts と todo-count.spec.ts に API対応、全0非表示、未取得・失敗と復帰を実装。必要に応じ app.css で狭幅を調整する（L-002）。
3. 同ディレクトリの project-status-dots.ts と project-switcher.ts/html/css、両spec.ts でキャッシュから同じ規則で3列を数え、ドットと読み上げの重複を防ぐ。前後空白、大小文字、重複列、未取得、全0を確認（L-060）。
4. backend で go test ./...、frontend で npm test -- --watch=false と npm run build。Chromium で長い名前と3桁の値を使い、320、680/681、1100/1101、1440pxで余白を含めた重なり、候補表示を検証（L-1346）。
手順2・3とも Todo 2、Doing 0、Review 1 の混在時に表示・読み上げから Doing だけを省くテストを含める。
