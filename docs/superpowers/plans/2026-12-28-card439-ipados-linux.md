# #439 iPadOS と Linux の追加 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 既存の5候補と独立に iPadOS と Linux を選べるようにし、本番の対象2件を更新する。

**Architecture:** Go の候補と Angular の選択肢を拡張する。既存の保存列、API、ヘッダーのリスト表示を使い、利用者のプロジェクトの値はデプロイ後に個別に更新する。

**Tech Stack:** Go、MySQL 8.4、OpenAPI、Angular、Vitest、Edge

**Spec:** [対象環境の設計](../specs/2026-12-28-card439-ipados-linux-design.md)

## 1. API の入力と保存

対象は `backend/internal/kanban/`。順序は Web、Android、iOS、iPadOS、Windows、Mac、Linux とする。

- [ ] `project_platforms_test.go` と `project_platforms_api_test.go` で、Linux を拒否する旧テストの候補外の例を FreeBSD に替える。逆順の7件、新候補の一方だけ、iOS と iPadOS の併用、重複・表記違いの拒否を確認する。許可のない人の更新拒否、ほかの項目の更新での保持と全解除も実行する（L-049、L-458）。
- [ ] `project_platforms_integration_test.go` で全7件を保存し、初期化の再実行・改名・再取得でも値が保たれることを確かめる。使い捨て MySQL に KANBAN_TEST_DSN を向け、`backend` で `go test -count=1 -run ProjectPlatforms ./internal/kanban` が新しい値を拒否して失敗することを確認する。
- [ ] `project_platforms.go` の `normalizeProjectPlatforms` の候補を7件にして再実行する。カンマ区切りの保存値は VARCHAR(64) に収まる（L-836）。`go vet ./...`、`go build ./...`、実 MySQL を使う `go test -count=1 -timeout 45m ./...` を通す。
- [ ] `docs/openapi.yaml` の説明、ProjectPlatforms の enum と maxItems を更新し、`README.md` の設定手順を揃える。ルート検査と7件の実応答に対するスキーマ検証を行う。

## 2. 設定画面とヘッダー

- [ ] `frontend/src/app/projects.spec.ts` で7候補のラベルと順番、既存の iOS を保って新候補を追加し iOS だけ外せること、保存要求を検査する。変更前に失敗を確認する。`app.spec.ts` のヘッダーにも全7件の例を使い、切替と解除を確認する。
- [ ] `frontend/src/app/models.ts` の PROJECT_PLATFORMS を同順に拡張する。型は引き続き定数から導出する。`frontend` で `npm test -- --watch=false` と `npm run build` を実行する。
- [ ] 実ブラウザで7件を選び、API の保存・再読込・切替・解除まで確認する。選択肢と API、OpenAPI の候補名・順序・上限を突合する（L-8221）。幅320px、横向き568×320、PC で折り返し、案内帯・チャットの位置、検索、プロジェクト一覧の末尾、保存ボタンを確認する（L-671、L-8338）。

## 3. 反映と登録

- [ ] レビュー後に設計と計画、API と対応テスト・仕様、画面と対応テスト・説明に分けてコミットする。最新 main への rebase 後に `./scripts/security-checks.sh` を実行し、全項目の成功と main の一致を確認してマージする。
- [ ] マージ済みの main から本番イメージをビルドする。Cloud Run の現在の設定を維持し、新リビジョンへの配信、ヘルスチェック、配信ファイルを確認する。
- [ ] 本番 API の一覧で ID・名前・リポジトリ・現在値を照合する。video-marker は iOS、Mac から iPadOS、Mac に、prompt-ide は Windows、Mac から Windows、Mac、Linux に更新する。変更済みなら送信しない。想定外の差異は書き込む前に調べる。対象の platforms だけを PATCH し、再取得で全件を比較する。通信結果が不明なら再送前に再取得する。
