# #226 AIチャット画像貼付 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** プロジェクト AI チャットの compose で画像をペースト／選択し、モデルへ image block として渡し、履歴にサムネを出す。

**Architecture:** JSON に base64 を載せない。`POST .../ai-chat-images` で先アップロード → チャット POST は `imageIds` のみ（既存 128KiB decode / nginx 6m を維持）。DB に blob を保持し、送信 tx で `message_id` を紐づけ。モデルへは当該 user ターンの画像を必ず載せ、履歴の過去ターン画像は直近 1 user のみ再投入。

**Tech Stack:** Go (kanban handler / MySQL), Angular + Vitest, OpenAPI, 既存 `paste-content` / `prepare-attachment-uploads` / Anthropic `NewImageBlockBase64`

**Design:** `docs/superpowers/specs/2026-12-01-card226-ai-chat-image-paste-design.md`

---

## ファイル責任

| パス | 責任 |
| --- | --- |
| MySQL migrate（新規） | `project_ai_chat_images` |
| `backend/.../ai_project_chat_image_*.go`（新規寄り） | upload / content GET / MIME・所有者検証 |
| `ai_project_chat_post.go` + decode | `imageIds`・空本文・replace 禁止・tx 紐づけ |
| `aichat/chatter_tools.go` + ChatTurn | image block 組立・履歴 N=1 |
| `handler.go` + OpenAPI | ルート・契約 |
| `frontend/.../project-ai-chat*` + rules/stream | paste/file/pending/upload/`imageIds` |
| 画像限定 prepare ラッパ | PDF 除外 |

**触らない:** 一般 `decode()` 128KiB、nginx 6m、item attachments field、legacy item ai-chat、replace 画像差し替え UI

---

### Task 1: DB + upload/content API（BE）

**Files:** migrate + DDL 定数、`001_schema.sql`、`initializeProjectAIChat` 挿入、`ai_chat_image_*.go`、`handler.go`、`mysql_test` テーブル一覧、**OpenAPI（upload/content をこの Task で入れる）**、tests

- [x] テーブル `project_ai_chat_images`。`message_id` → messages **ON DELETE CASCADE**；`project_id` → projects **ON DELETE CASCADE**
- [x] `POST .../ai-chat-images`：`file` のみ；sniff+宣言一致；≤5MiB；MaxBytes 添付同系
- [x] `GET .../content`：所有者 200（紐づけ後も user_id）；401/404。**TimeoutHandler は添付 content と同系に除外**（5MiB ストリーム）
- [x] memory/mysql harness にテーブル追加；テスト 201/400/200/401/404 →コミット

### Task 2: チャット POST の imageIds + 応答 images + tx

**Files:** `ai_project_chat_post.go`, store（**message_id→images 一括付与**、N+1 回避）, OpenAPI `imageIds`/message.images, tests

- [x] `imageIds`；空本文+IDs；replace+IDs / 不正・他人・紐づけ済・>4・**重複** → 400
- [x] **保存段階**の同一 tx: message INSERT + `message_id` 更新（モデル呼び出しは Task 3。順序は設計どおり 読込→モデル→保存）
- [x] GET/list/POST/SSE の user に `images[]`；assistant 無し
- [x] テスト列挙 →コミット

### Task 3: モデルへ image block

**Files:** ChatTurn 拡張, 送信前の **imageIds→bytes 読込**, `turnParams`, history 画像 N=1, tests

- [x] 保存**前**に pending IDs から bytes を読み ChatTurn へ（text→images 順）
- [x] 過去 user 画像再投入は定数 N=1（`historyTurns` とは別）
- [x] モックで image block 固定→コミット

### Task 4: FE compose + 履歴サムネ

**Files:** `project-ai-chat.*`（**確定メッセージの `images[]` 表示**）, rules（`checkDraft` が pending 数を受け取る）, stream, **`api.ts`**（upload + `imageIds` + `ProjectAIMessage.images`）, specs；画像限定 prepare

- [x] clipboard/resize/PDF除外/file；upload；pending；busy **ヒント**；仮サムネ；**履歴行サムネ**
- [x] `checkDraft(text, pendingCount)` 規約；POST `imageIds`
- [x] テスト: AC1・5枚目/PDF・空本文・busy・imageIds・履歴表示 →コミット

### Task 5: 受け入れ固定 + 結果節

**Files:** 設計/プラン結果節（OpenAPI は Task1–2 で投入済みの確認）

- [x] AC1–7。**AC6**: POST に base64 無し / `imageIds` のみを契約テスト
- [x] 設計「結果」更新；`npm test` + 該当 `go test` 緑 → docs コミット → PR 準備

## 結果

### ローカル

- BE: `go test ./internal/aichat/ ./internal/kanban/` 緑
- FE: prepare / rules / stream / project-ai-chat specs 緑
- OpenAPI: upload/content/`imageIds`/message `images` 済み
- AC6: `buildProjectAIChatPostBody` が `imageIds` のみ（base64 無し）を固定

### PR 後

- （マージ後）
