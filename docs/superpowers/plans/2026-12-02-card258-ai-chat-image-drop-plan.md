# カード #258 AI チャットの画像のドラッグ＆ドロップ 実装プラン

設計書: `docs/superpowers/specs/2026-12-02-card258-ai-chat-image-drop-design.md`

知見の確認: L-1614（グローバル CSS）は今回の変更（CSS なし）に無関係。テストは「付け忘れを検出する」L-1617 と同じく、赤を先に確認し、変異で赤になることを確かめる。

## 実施状況

Task 1〜3 は実施済み。Task 1: `dataTransferHasFiles` のテストを先に書き、未実装で赤（import できない）を確認してから実装し、`paste-content.spec.ts` は 19 件が緑。Task 2: 受け口（`section.ai-chat`）のテスト 8 件（it.each の 3 件を含む）を先に書き、未実装で 7 件が赤（テキストのドラッグを扱わないテストは、未実装でも緑）になることを確認してから、`onChatDragOver` / `onChatDrop` と `section` の `(dragover)` / `(drop)` を実装した。`project-ai-chat.spec.ts` は 167 件が緑。Task 3: 変異 10 通り（① drop の binding を外す、② `dataTransferHasFiles` を常に偽、③ dragover の `preventDefault` を外す、④ drop の `preventDefault` を外す、⑤〜⑦ `editing()`・`sending()`・`composeInactive()` の判定を外す、⑧ binding を `form` だけへ戻す、⑨ 偽の `DataTransfer`: `types` に `Files` 無し／`Files` はあるが `files` が空）がすべて赤になった（赤になったテストは 1〜7 件）。`npm test`（契約・単体・`ng test` 156 ファイル）が緑、`npm run build` はエラー 0。マージ後の本番での合成 `drop` の確認は、マージ後に行う。Task 2b（送信後のサムネイル）: 先にテストを書き、送信直後に blob が revoke される現状で赤になることを確認してから修正した。変異 4 通り（完了時の解放を外す、失敗時の解放を外す、中止時の解放を外す、送信時に revoke する元の挙動）がすべて赤。`npm test` は 1848 件が緑、`npm run build` はエラー 0。Task 4（コミット）は未実施。

## Task 1: `dataTransferHasFiles`（純粋関数）

- `frontend/src/app/paste-content.spec.ts` に先にテストを書く: `types` が `['Files']`・`['text/plain','Files']` で真、`['text/plain']`・`[]`・`null`・`undefined` で偽。
- 未実装でテストが赤になる（関数が無い）ことを確認する。
- `frontend/src/app/paste-content.ts` に `export function dataTransferHasFiles(dt: DataTransfer | null | undefined): boolean` を足す（`Array.from(dt?.types ?? []).includes('Files')`）。テストが緑になる。

## Task 2: 受け口のドロップ

### テストの準備（`project-ai-chat.spec.ts`）

- `setup` の `api` の型と `stubs` に `uploadProjectAIChatImage` を足す。既定は `vi.fn((_projectId: number, file: File) => of({ id: 101, contentType: file.type, contentUrl: '/api/x/101' }))`。
- jsdom は `URL.createObjectURL` / `URL.revokeObjectURL` を持たない。`describe` 内の `beforeEach` で元の値を保存し（`const orig = { create: URL.createObjectURL, revoke: URL.revokeObjectURL }`）、`URL.createObjectURL = vi.fn(() => 'blob:test')`、`URL.revokeObjectURL = vi.fn()` を代入する。元に戻すのは、既存の外側の `afterEach`（`TestBed.resetTestingModule()` を呼ぶもの）より後にする。ネストした `afterEach` は外側より先に走るので、そこで戻すと、破棄時の `clearPendingImages` → `revokeObjectURL` が未定義の関数を呼んで落ちる。そのため、ネストした `afterEach` の先頭で `TestBed.resetTestingModule()` を呼んでから戻す（二重に呼んでも害は無い）。元が `undefined` なら `delete`。
- 画像ファイルは `new File(['x'], 'a.png', { type: 'image/png' })`（非空）にする。jsdom には `createImageBitmap` が無く、`resizeImageForUpload` は「サイズが 0 より大きく 5MiB 以下なら原本を返す」ので、この形でアップロードまで進む（空の File では `resizeRejected` に数えられ、アップロードが呼ばれない）。
- ドロップのイベントは、`new Event('drop', { bubbles: true, cancelable: true })` に `dataTransfer` を `Object.defineProperty` で付けて作る（jsdom に `DragEvent` が無いため）。`dataTransfer` はヘルパー `fileDrag(files)` で作る: `{ types: ['Files'], files, items: [] }`（`types` と `files` を同時に持つ）。テキスト版は `textDrag()`: `{ types: ['text/plain'], files: [], items: [] }`。`dragover` も同じヘルパーを使う。
- サムネイルの数は `f.nativeElement.querySelectorAll('.ai-chat-pending-thumb')`。アップロードは素の Promise の連鎖（`prepareAiChatImageUploads` → `uploadImagesInOrder`）を経由するので、`await f.whenStable()` だけに頼らず、`await vi.waitFor(() => { f.detectChanges(); expect(thumbs(f)).toHaveLength(1); })` で待つ。
- 状態の作り方（`c` は `setup` が返すコンポーネント）: 編集中は、最後のユーザー発言がある会話を表示した状態で `c.startEdit(m1)`（または `c.editingFromMessageId.set(m1.id)`）。送信中は `c.sending.set(true)`。入力が無効は `c.creditsLoading.set(true)`。処理中は `c.imageBusy.set(true)`。4 枚は `c.pendingImages.set([4 件の { id, contentType, contentUrl, previewUrl }])`。各設定のあと `f.detectChanges()`。
- 判定の呼び出しを確かめるため、`vi.spyOn(c as unknown as { attachImages: (files: File[]) => Promise<void> }, 'attachImages')` を使うテストを分け、「受け付けない状態では `attachImages` が呼ばれない」を見る（`attachImages` 自身も編集中を見るので、アップロードの有無だけでは `onChatDrop` 側の判定を区別できないため）。

### テスト（先に書く。`describe('chat images (#258)')`（ドロップと送信後のプレビューの両方を入れる））

1. 画像ファイルの `drop`（`section.ai-chat` へ）→ `uploadProjectAIChatImage` が 1 回呼ばれ、`.ai-chat-pending-thumb` が 1 枚になり、イベントの `defaultPrevented` が真。
2. ファイルありの `dragover` → `defaultPrevented` が真。
3. テキストだけの `dragover` と `drop`（`textDrag()`）→ `defaultPrevented` が偽で、アップロードは呼ばれず、`attachImages` も呼ばれない。
4. 受け付けない状態（編集中・送信中・入力が無効の 3 通り）の `drop` → `defaultPrevented` は真で、`attachImages` もアップロードも呼ばれず、エラー文言（`.ai-chat-error` 等。実際のクラスは実装時に確認）も出ない。
5. 受け口は最も外側: 入力フォーム内のボタン（「削除」など。先に画像を 1 枚追加して出す）、やりとりの一覧（`.ai-chat-list`）、履歴を開いたときの会話の一覧（`openHistory(f)` の後の `.ai-chat-conversation-list`）の上へ落としても受ける（イベントを子孫から送り、バブリングで届く）。
6. 画像が既に 4 枚ある状態の `drop` → アップロードは呼ばれず、「一度に追加できる画像は4枚までです。」が出る。画像の処理中（`imageBusy` が真）の `drop` → 「画像の処理中です。終わってから追加してください。」が出る。処理中かつ 4 枚のときは、処理中の文言が先に出る（`attachImages` の判定順）。画像以外（PDF）を混ぜると、種類の文言（`AI_CHAT_IMAGE_HINT`）が優先されて出る（既存の `aiChatImagePlanNotice` の優先順位。設計書の注を参照）。
7. 未実装でテスト 1・2・4・5・6 が赤になることを確認する。

### 実装

- `project-ai-chat.ts` に `onChatDragOver(event: DragEvent)` と `onChatDrop(event: DragEvent)` を足す。どちらも `dataTransferHasFiles(event.dataTransfer)` が偽なら何もしない。真なら `event.preventDefault()`。`onChatDrop` は、さらに `this.imageAttachLocked()`（`composeInactive() || sending() || editing()` をまとめた computed。`imageAttachInactive` もこれを使う）なら戻り（無言）、それ以外は `filesFromDataTransfer` の結果が空でなければ `void this.attachImages(files)`（処理中・上限の文言は `attachImages` と `prepareAiChatImageUploads` が出す）。
- `project-ai-chat.ts` の import（`paste-content` から `clipboardFilesToAttach` を読んでいる行）に `dataTransferHasFiles` と `filesFromDataTransfer` を足す。
- 実装後、`cd frontend && npm test`（`setup` のスタブ追加が他の spec に影響しないことの確認を含む）を回し、緑を確認する。
- `project-ai-chat.html` の最も外側の `<section class="ai-chat">` に `(dragover)="onChatDragOver($event)"` と `(drop)="onChatDrop($event)"` を足す。

## Task 2b: 送信後のサムネイル（ローカルレビュー第 1 周で追加）

- `project-ai-chat.spec.ts`（`describe('chat images (#258)')`）に先にテストを書く: 回答が保存されるまで仮のユーザー発言のサムネイル（`blob:p7`）が残り、`URL.revokeObjectURL` が呼ばれないこと。保存後・失敗後・チャットの破棄後に呼ばれること。`Subject` で回答を制御する。送信直後に revoke される現状で赤になることを確認する。
- `project-ai-chat.ts`: `send()` の `clearPendingImages()` を `pendingImages.set([])` と `imageBusy.set(false)` に替える。`releaseJobPreviews(job)`（`job.pendingForStream` を `revokePendingPreview`）を足し、完了・失敗（どちらの分岐も）・中止（`abort` のイベント）・待機中のジョブを捨てる経路（`clearSendQueue`、`drainSendQueue` の `continue`）で呼ぶ。
- 変異: 送信時に revoke する（元の挙動）、完了・失敗・中止の解放を外す。それぞれ赤になる。

## Task 3: 検証

- 変異（元へ戻してから次へ。各回、対応するテストが赤になる）: ① `section` の `(drop)` を外す ② `dataTransferHasFiles` を常に偽にする ③ `onChatDragOver` の `preventDefault` を外す ④ `onChatDrop` の `preventDefault` を外す（テスト 1 の `defaultPrevented`）⑤ `onChatDrop` の `editing()` の判定を外す（`attachImages` のスパイで検出）⑥ `sending()` の判定を外す ⑦ `composeInactive()` の判定を外す（入力が無効の状態で、`attachImages` が呼ばれる）⑧ 受け口を `form` だけに戻す（binding を `form` 要素へ移す。会話の一覧への `drop` のテストが赤）⑨ `types` から `Files` を除いた偽物、`files` を空にした偽物で、ドロップのテストが赤になること。
- `cd frontend && npm test` が緑。`npm run build` がエラー 0。
- 実機の確認は 2 段に分ける。マージ前は、ユニットテスト（jsdom で `section` へ合成 `drop`）・変異・ビルドが証拠。このコンポーネントを単独で開く手段（バックエンド無しで認証とプロジェクトを通すもの）は無く、本番を proxy する検証ページは作らない。マージ後（デプロイ後）は、本番のドックと `/ai-chat` で、`XMLHttpRequest.prototype.send` を差し替えて本番へ書き込まない形で、合成の `drop` を送り、サムネイルが出ること・テキストのドラッグで影響が無いことを確かめ、結果を完了報告に書く（デプロイされていなければ「未確認」と書く）。実ドラッグは自動化できないので、完了報告に「実ドラッグは未確認」と書く。

## Task 4: コミット

- 責務ごと: ①`paste-content`（関数とテスト）②入力フォームのドロップ（`project-ai-chat`）③設計書とプラン。
