# #226 AIチャットに画像を貼れるようにする

## 背景

プロジェクト AI チャット（`ProjectAiChat`）の compose は textarea + テキスト `message` のみ。貼付・添付 UI は無く、POST も JSON テキストだけ。コメント側には画像貼付があるがアイテム添付 API 依存。カード本文は空。

**制約（実装前に確定）**: 既存 `decode()` は JSON **128KiB**、nginx `client_max_body_size` は **6m**。画像を base64 でチャット JSON に同梱する案は 4×5MiB で両方を破るため採用しない。

## ゴール

- compose で画像を **ペースト** と **ファイル選択** できる
- 送信ターンで Anthropic **image block** として渡る
- 履歴 UI にサムネ（認証付き content URL）
- 制約: jpeg/png/webp/gif、各 ≤5MiB（縮小後）、**1 ターン最大 4 枚**、PDF 不可

## 非ゴール

- アイテム添付 field（description/solution/comment）への依存
- PDF・動画・5 枚以上・D&D（compose に DnD 無しのまま）
- レガシー item `ai-chat` への画像
- #163 `replaceFromMessageId` での画像差し替え（新規送信のみ。replace 時に `imageIds` があれば **400**）
- JSON body への base64 同梱 / 128KiB・6m の一律引き上げ（チャット画像専用 multipart で回避）

## 推奨方針（A'）: 先アップロード → imageIds で送信 → メッセージ紐づけ → image block

1. **アップロード API（新規）**  
   - `POST /api/projects/{projectId}/ai-chat-images` multipart `file` のみ。  
   - 認証必須。MIME sniff + 宣言一致、≤5MiB、画像のみ。  
   - 行は `project_ai_chat_images`（`id`, `project_id`, `user_id`, `content_type`, `bytes`, `message_id NULL`, `created_at`）。未紐づけは送信前プレビュー用。`message_id` → `project_ai_messages(id)` **ON DELETE CASCADE**。`project_id` → `projects(id)` **ON DELETE CASCADE**（未送信行の孤児防止）。  
   - 応答: `{ id, contentType, contentUrl }`。`contentUrl` = `/api/projects/{projectId}/ai-chat-images/{id}/content`。  
   - MaxBytes / multipart は添付と同系（単体 ≤5MiB + overhead）。nginx 6m 内。
2. **フロント**  
   - `clipboardFilesToAttach`（text+html 時ファイル捨て）+ 画像限定 prepare（PDF 除外）+ resize。  
   - 貼付/選択 → 即アップロード → pending `{id, previewUrl}`。busy 中の再貼付・再送はコメント同系ヒント。  
   - `checkDraft`: テキスト空でも pending ≥1 で OK。  
   - ストリーム仮 user にも pending サムネを FE だけで表示。done 後はサーバの `images` に差し替え。  
   - チャット POST: 既存 JSON + `imageIds?: number[]`（0〜4）。**base64 は載せない**（128KiB 維持）。
3. **チャット POST**  
   - `decodeProjectChatRequest` は従来 `decode()`（128KiB）。`imageIds` のみ追加。  
   - 空本文: 画像 ID が 1 つ以上なら message 空可（FE `checkDraft` と BE を同じ規則）。  
   - 各 ID は同一 project・同一 user・`message_id IS NULL`。不正・他人・紐づけ済み・件数 >4・**重複 ID** → 400。  
   - `replaceFromMessageId` と `imageIds` 同時 → 400。  
   - **呼び出し順（現行と同じ）**: 画像 bytes を ID から読み ChatTurn に載せ → モデル呼び出し → **同一 tx** で user メッセージ INSERT と `message_id` 更新（失敗時ロールバック。モデル成功後の保存失敗は既存ターン失敗扱いに合わせる）。
4. **GET 会話 / list / POST・SSE 応答**  
   - user メッセージに `images?: { id, contentType, contentUrl }[]` を全経路で付与（assistant は無し）。
5. **content GET**  
   - 所有者（画像行の user_id）かつ project 一致のみ 200。未認証 401。他人・無しは **404**（存在漏洩しない）。  
   - `message_id` 付きでも所有者チェックは user_id 基準（会話所属は project_id + user 所有会話経由で担保してよい）。
6. **モデル呼び出し**  
   - 履歴の **直近 user ターン（今回送るメッセージ）** の画像は必ず image block。  
   - **それより前の user ターン**は、テキスト履歴幅（既存 `historyTurns`）とは別に、**画像再投入は直近 N=1 user のみ**（定数 `projectChatImageHistoryTurns = 1`）。それ以前の user はテキストのみ。UI サムネは全件。  
   - content ブロック順: **text（空なら省略）→ image×N（position 昇順）**。
7. **知見再利用**  
   - #145 系: busy ガード、MIME sniff、合計/枚数上限、画像限定ラッパ（L-001 / L-018 / L-836 相当の注意）。

### 却下

| 案 | 理由 |
| --- | --- |
| JSON base64 同梱 | 128KiB decode と nginx 6m を破る |
| アイテム attachments + markdown | フォーカス無し不可。モデルが認証 URL を読めない |

## 失敗・境界

| 状況 | 期待 |
| --- | --- |
| 非画像 / PDF / >5MiB / 5 枚目 | FE+BE 400 |
| 不正 ID / 他人 / 紐づけ済み | 400 |
| replace + imageIds | 400 |
| busy・prepare 中の再送 | ヒント、破棄しない黙殺禁止 |
| 画像のみ | 送信可 |
| content GET | 401 / 404 / 所有者 200 |

## 受け入れ

1. PNG ペースト → アップロード → プレビュー → 送信 → 履歴サムネ。送信中も FE 仮サムネ。  
2. ファイル選択 JPEG・本文空で送信可。  
3. 5 枚目・PDF 拒否（テスト）。  
4. モデル向け組立モックで、当該 user ターンに `image` block がある。  
5. content GET: 所有者 200、未認証 401、他人 404。  
6. chat POST が 128KiB 超の base64 を必要としないこと（`imageIds` のみ）。  
7. FE `npm test` + BE 該当テスト緑。OpenAPI に upload / content / `imageIds` / message `images` を追記。`handler.go` にルート登録。

## 主な変更箇所

- FE: `project-ai-chat.*`, stream/rules, specs  
- BE: upload/content handlers, `ai_project_chat_post.go`, ChatTurn/turnParams, MySQL migrate, `handler.go`, OpenAPI  
- 設定: nginx / decode の **一般上限は変更しない**

## 結果

- 方針 A' どおり実装: multipart 先アップロード → `imageIds` → tx で `message_id` 紐づけ → Anthropic image block（text→images、履歴画像 N=1）
- FE: compose ペースト／ファイル選択、pending サムネ、busy ヒント、履歴 `images[]` サムネ、`checkDraft(text, pendingCount)`
- 一般 `decode()` 128KiB / nginx 6m は変更なし
