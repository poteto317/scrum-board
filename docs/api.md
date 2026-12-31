# API 案内（非規範）

**契約の正本は [OpenAPI（`docs/openapi.yaml`）](openapi.yaml) です。** フィールド仕様・ステータスコード・認証要否・バリデーションは OpenAPI を見てください。このファイルは AI／CLI 向けの短い入口だけです。

## 共通: Origin と Content-Type（#172）

- GET・HEAD・OPTIONS 以外の要求は、`Origin` が `PUBLIC_ORIGIN`（未設定ならリクエストの origin）と一致しないと 403（`リクエスト元が不正です。`）になります。`Origin` が無く `Sec-Fetch-Site` が `cross-site` / `same-site` の場合も 403 です。`Origin` も `Sec-Fetch-Site` も無い要求（curl・MCP・定期ジョブ）は検証しません。この 403 は、各 API のエラーの順序より先に判定します。
- JSON の本文を受け取る API は、`Content-Type: application/json` でないと 415 になります。本文は `{message}` です。`POST /api/items/refined`、アイテムとプロジェクトの ai-chat、`PUT /api/ai/credits` だけは `{code: "unsupported_media_type", message}` です。本文の無い更新（DELETE など）は Content-Type を問いません（ただし定期ジョブの 7 ルート `POST /api/archive/auto-archive`・`POST /api/recurring/run`・`POST /api/trash/purge`・`POST /api/sessions/purge`・`POST /api/sprints/run-weekly`・`POST /api/ai-chat-images/purge`・`POST /api/trials/purge` は、本文が無くても `application/json` 必須）。

## by-number と列名 status

画面の `ITEM-007` や `/items/7` は公開タスク番号 `7` です。内部 ID とは別です。生成 AI から列を動かすときは内部 ID の `PATCH /api/items/{id}` を推測で使わず、公開番号の status API を使います。

エージェント（curl・スクリプト・MCP）が Todo のアイテムをほかの列へ動かすときは、`assignee` が必須です。`Cursor` / `Claude` / `Codex` / `Antigravity` のうち、自分に当たるものを、状態の変更と同じ要求で送ります。

- 無いとき、空のとき、4 つ以外のときは 400（`code` は `assignee_required`）で、アイテムは変わりません。既に対応者が入っていても必要です。
- `PATCH /api/items/{id}` で `columnId` を変えるときも同じです。
- Todo 以外からの移動と、Todo へ戻す移動では任意です。送ると、列と一緒に保存します。
- 画面での操作には必要ありません。`Origin` か `Sec-Fetch-Site` のある要求を、画面からの要求とみなします。

## プロジェクトの参加者

プロジェクトを使えるのは、参加者と管理者だけです。参加していないプロジェクトは、存在しないプロジェクトと同じ応答になります。アイテムの閲覧を「公開」にしても、参加者以外には見えません。

- `GET /api/projects` は使えるプロジェクトだけを返します。`canManage` が `true` なら、参加者の管理とプロジェクトの削除ができます（作成者と管理者）。`hiddenProjectIds` は、呼んだ人が画面の選択の一覧から隠したプロジェクトの id です。`projects` からは除きません。
- `PUT /api/projects/{id}/hidden` に `{"hidden": true}` を送ると、画面のヘッダーの選択の一覧から、そのプロジェクトを隠します（`false` で戻します）。自分だけの設定で、ほかの参加者には影響しません。プロジェクト限定の API キーでは使えません。新しく参加すると、表示に戻ります。
- `GET /api/projects/{id}/tech-doc` で、プロジェクトの技術情報（`techStack`、`infrastructure`、`environments`、`notes`）を読みます。`PUT` は、4 つの欄と、読んだときの `version` をすべて送り、まとめて置き換えます。各欄は 10,000 文字までです。その間にほかの人が保存していれば、何も変えずに 409（`code` は `tech_doc_conflict`）で、`current` に今の内容を返します。プロジェクト限定の API キーでは使えません。
- `GET /api/projects/{id}/members` で参加者の一覧、`POST` に `{"loginName": "..."}` で追加（管理者だけ）、`DELETE /api/projects/{id}/members/{userId}` で削除します。自分の id を指定すると、そのプロジェクトから抜けます。作成者は外せません。
- 作成者は、`POST /api/projects/{id}/invitations` に `{"loginName": "..."}` で招待します。そのログイン名の人がいてもいなくても、応答は同じです。既に参加者なら 409（`already_member`）、招待中が 20 件なら 409（`invitation_limit`）です。招待は 14 日で切れます。`GET` で招待中の一覧、`DELETE /api/projects/{id}/invitations/{invitationId}` で取り消しです。断られた招待も、期限までは一覧に残ります。
- 招待された人は、`GET /api/invitations` で一覧を見て、`POST /api/invitations/{id}/accept` で参加し、`/decline` で断ります。招待した時にいなかった人には、後から同じ名前で登録しても届きません。もう一度招待すると届きます。
- 管理者以外が作れるプロジェクトは 3 件までです。超えると 409（`code` は `project_limit`）です。参加しているだけのプロジェクトは数えません。
- 管理者以外が作ったプロジェクトのアイテムは 2,000 件まで（アーカイブとゴミ箱を含む）、繰り返しルールは 20 件まで（止めているルールを含む）です。作成と、ほかのプロジェクトからの移動は、超えると 409（`code` は `item_limit`、`recurring_rule_limit`）です。編集と、アーカイブやゴミ箱から戻す操作は、断りません。管理者の操作には、この上限はありません。上限のために作れなかった繰り返しの実行は、`skipped` に数えます。
- 使用中のプロジェクト（`activeProjectId`）は利用者ごとです。使えるプロジェクトが 1 つも無いときは `0` になり、`projectId` を省いた一覧の取得は空、アイテムなどの作成は 400（プロジェクトの作成はできます）、番号や id を指定する操作は 404 です。
- `GET /api/users` は、管理者以外には自分と同じプロジェクトの参加者だけを返します。
- AI の全体の使用量は、管理者だけに返します。ほかの人には、`GET /api/ai/usage` は 403、`GET /api/ai/credits` は `usedTokens` が 0、`limitTokens` と `remainingTokens` が null になります。全体の上限に達したときだけ、`unlimited` が false、`remainingTokens` が 0 です。自分の今日の残りは `daily` にあります。
- 共通のコマンドのテンプレートを見られるのは、管理者と、管理者が作ったプロジェクトの参加者です。ほかの人には、テンプレートの一覧、初期の組、アイテムの表示セットの GET が空になり、表示セットの PUT は 403 です。

## 会員登録

`POST /api/auth/signup` は、`SIGNUP_ENABLED=true` のときだけ、ログイン無しで使えます。`{"loginName": "...", "password": "...", "displayName": "..."}` を送ると、一般の利用者（`member`）を作り、201 とセッションの Cookie を返します。`displayName` は省略できます。

- `GET /api/public-config` の `signup` が `true` なら有効です。無効なら 403（`signup_disabled`）です。
- 使えないログイン名は 409（`login_name_taken`）です。ほかの人と似た名前（`taro` と `tar0` など）と、予約した名前（`admin` など）も含みます。
- 登録できるのは、24 時間で、同じ接続元から 5 人、全体で 100 人（`SIGNUP_DAILY_LIMIT`）までです。超えると 429（`signup_network_limit`、`signup_daily_limit`）です。使えない名前が続くと 429（`signup_attempts`）になり、15 分待つと戻ります。

## お試し

`POST /api/auth/trial` に `{}` を送ると、`TRIAL_ENABLED=true` のときだけ、ログイン無しで、一時的な利用者と見本のプロジェクトを作り、201 とセッションの Cookie を返します。始めてから 24 時間で使えなくなり、データごと消えます。

- `GET /api/public-config` の `trial` が `true` なら有効です。無効なら 403（`trial_disabled`）です。無効にすると、使っている途中のお試しも 401 になります。
- 始められるのは、24 時間で、同じ接続元から 5 回、全体で 50 回（`TRIAL_DAILY_LIMIT`）までです。超えると 429（`trial_network_limit`、`trial_daily_limit`）です。途中で失敗した分も数えます。同じ接続元から同時に始めると 503（`trial_busy`）になることがあります。
- お試しの利用者だけ、`GET /api/auth/me` とログインの応答に `trialEndsAt`（消える時刻）が付きます。
- 参加者の変更と招待、API キー、外部アカウントの連携、パスワードの変更、添付と画像の追加、アイテムのコマンドのテンプレートの選択は、403（`trial_forbidden`）です。リンクと PR のタイトルは外部へ取りに行かず、共通のコマンドのテンプレートは空で返します。`GET /api/ai/usage` は管理者専用なので 403 です。
- 変更（`GET` と `HEAD` 以外）は 500 回までです。超えると 429（`trial_write_limit`）です。ログアウト、アイテムの検索、リンクと PR のタイトルの問い合わせは数えません。
- AI は、「AIに聞く」と、校正・AI での起票を合わせて 3 回までです。超えると 429（`ai_daily_limit`）です。日が変わっても戻らないので、`GET /api/ai/credits` の `daily.resetAt` は空文字です。会員登録した人とお試しの人の合計の上限（既定は 1 日 200 件）に達したときも 429（`ai_shared_daily_limit`）です。
- 繰り返しルールと毎週のスプリントは設定できますが、定期ジョブはお試しのプロジェクトを飛ばします。
- お試しの利用者とそのプロジェクトは、管理者の一覧や検索に出ません。
- `POST /api/trials/purge`（定期ジョブ）は、期限を過ぎたお試しを消し、`{"purged": 件数}` を返します。お試しが無効なときは、期限を待たずにすべて消します。

## ラベル

ラベルは 1 つのプロジェクトに属します。`GET /api/labels?projectId={projectId}` で一覧、`POST /api/labels?projectId={projectId}` で作成します（省くと使用中のプロジェクト）。上限はプロジェクトごとに 200 件です。

- アイテムの `labelIds` に指定できるのは、アイテムのプロジェクトのラベルだけです。それ以外は、存在しない id と同じ 400 になります。
- アイテムの `projectId` を変えると、付いているラベルは移動先の同じ名前のラベルに替わります。無ければ、移動先に同じ名前と色で作ります。作ると 200 件を超えるときは、409 で移動しません。`labelIds` も送ると、引き継がずに、指定した移動先のラベルに置き換えます。
- アイテムの `projectId` を変えると、列は移動先の同じ名前の列（大文字と小文字は区別しません）に替わります。無ければ Todo に入ります。`columnId` も送るときは、移動先のプロジェクトの列の id にします。
- 名前や色の変更と削除ができるのは、そのプロジェクトの参加者と管理者です。それ以外には 404 を返します。
- プロジェクトを削除すると、そのプロジェクトのラベルも消えます。

## 絞り込みとヘッダーメニュー

`/api/list-filter`（ボードとバックログの絞り込み）と `/api/header-menu`（ヘッダーメニューで隠す項目）は、ログインした利用者の、プロジェクトごとの設定です。ほかの利用者の設定は読めません。

- `?projectId={projectId}` でプロジェクトを指定します。省くと使用中のプロジェクトです。使えないプロジェクトは、存在しない id と同じ 400 になります。
- 使えるプロジェクトが無い利用者には、`GET` は初期値を返し、`PUT` は 400 になります。
- 絞り込みの `statusIds` と `labelIds` のうち、そのプロジェクトで使えない列とラベルの id は、保存するときも読むときも除きます。

## 列と表示の設定

`GET /api/board/meta`（列と設定）、`PATCH /api/board/settings`、`POST /api/columns` は `?projectId={projectId}` でプロジェクトを指定できます。使えないプロジェクトは、存在しない id と同じ 400 で、何も変えません。

- 列、列の並び順、`cardLayout`、`mobileBoardColumnId` はプロジェクトごとです。`projectId` を省くと、使用中のプロジェクトの列と設定を読み書きします。変えられるのは、そのプロジェクトの参加者と管理者です。
- 同じ名前の列でも、id はプロジェクトごとに違います。別のプロジェクトの列の id を送ると、存在しない id と同じ 400 です。`GET /api/board/meta` に `projectId` を付けて、対象のプロジェクトの列から id を探してください。番号と列名で動かす `PATCH /api/items/by-number/{number}/status` は、アイテムのプロジェクトの列から探します。
- 新しいプロジェクトには Todo、Doing、Review、Done、Close の 5 列ができます。
- 列の `projectIds` は、古い画面のために残した値で、いつもその列のプロジェクト 1 つです。表示対象を変える `PUT /api/columns/{id}/projects` は無くなりました。
- `PUT /api/columns/order` は、本文の `projectId`（省くと使用中のプロジェクト）の列を並べ替えます。`columnIds` には、そのプロジェクトの列を過不足なく入れます。合わなければ 409 です。
- `settings.activeProjectId` は、指定したプロジェクトではなく、使用中のプロジェクトです。プロジェクト用の API キーでは、キーのプロジェクトになります。
- `PATCH /api/board/settings` の本文の `activeProjectId` と `passwordMaxAgeDays` は、`projectId` に関わらない設定です。`cardLayout` か `mobileBoardColumnId` を変えるときだけ、使えるプロジェクトが要ります。
- `cardLayout` を `free` から `pack` に変えると、そのプロジェクトのカードだけを詰め直し、応答の `items` に入れます。

## アーカイブ

`GET /api/archive?projectId={projectId}&limit={1..200}&before={itemId}` で閲覧可能なプロジェクト別アーカイブをページ単位で取得します（`limit` 省略時 50、`before` 省略で先頭。応答は `{items, nextBefore}`）。Done・Close から10日経過したアイテムは毎日 03:30（Asia/Tokyo）に自動アーカイブされます。Done はプロジェクトごとに30件までで、作成・移動・復元でアイテムが Done に入ると、超えた分が、終わった時刻の古い順にその場でアーカイブされます（1回に100件まで。残りは次の操作、サーバーの起動時、毎日の処理で移ります）。アーカイブされたアイテムは、`POST /api/items/{id}/unarchive?projectId={projectId}` で編集権限のあるユーザーが元の列（Done または Close）に戻せます。自動処理は Cloud Scheduler から `POST /api/archive/auto-archive` を呼び出し、`X-Scheduler-Token` を送信します。

## プロジェクトの AI チャット

`POST /api/projects/{id}/ai-chat` に `{"message": "...", "focusItemNumber": 12}`（`focusItemNumber` は任意）を送ると、AI がそのプロジェクトのアイテムを検索して答えます。AI が読めるのは、呼び出したユーザーが閲覧できるアイテムだけです（ゴミ箱は対象外）。サーバ上ではアイテムを直接書き換えません（書き換えは「提案」として返します。下記。フロントは `item_create` と `status_change`（横断検索オンの回答を除く）を応答直後に適用し、他 kind は利用者が画面で適用するまで反映しません）。回答までに数十秒かかることがあります（このリクエストだけ、制限時間は 50 秒）。`ANTHROPIC_API_KEY` と `OPENAI_API_KEY` がどちらも未設定なら `POST` は 503 です。1 人 1 日の上限（既定 20 件。アイテムのチャットと合計。管理者は対象外）に達すると 429（`code: ai_daily_limit`）です。会員登録した人とお試しの人には、全員の合計の上限（既定 1 日 200 件。校正と AI での起票も数えます）もあり、達すると 429（`code: ai_shared_daily_limit`）です。残りは `GET /api/ai/credits` の `daily` で分かります。合計の上限は、達したかどうか（`daily.sharedUsedUp`）だけが分かり、件数は管理者だけが `selfSignUpDaily` で見られます。詳しくは [ai-ops-limits.md](ai-ops-limits.md)。

答える AI は、本文の `"provider": "claude"` か `"provider": "openai"` で選べます。選べるものは `GET /api/ai/credits` の `chatModels`（`[{"provider": "claude", "model": "claude-haiku-5-5"}, …]`）で分かり、付けなければ先頭のもの（Claude の鍵があれば Claude）が答えます。鍵の無いものを選ぶと 503（`code: ai_not_configured`）で、ほかの AI には送りません。`openai` を選ぶと、質問、会話のやりとり、画像、答えるために読んだアイテムの内容が OpenAI へ送られます。1 日の件数と利用上限は、どちらを選んでも共通です。AI での起票・アイテム単位のチャットは Claude だけです。

校正（`POST /api/items/proofread`）も、本文の任意の `"provider"`・`"model"` で AI を選べます（`chatModels` の組）。どちらも付けなければ Claude の鍵の設定で校正します。`provider` だけなら、その提供元の先頭のモデルです。`model` だけ・知らない `provider`・空の `model`・一覧に無いか非表示の組は 400、選んだ提供元に使えるモデルが無ければ 503（`code: ai_not_configured`）で、ほかの AI には送りません。`openai` を選ぶと下書きが OpenAI へ送られます。`POST /api/items/refined` はこの 2 つを受け付けません。校正が使えるかは `formatConfigured` で分かります（Claude の鍵があるか、表示するモデルがあれば `true`）。

履歴は「プロジェクト × ユーザー」ごとの **会話** に分かれています（自分の会話だけが見えます）。

- `POST` の本文に `"conversationId": 3` を付けると、その会話に続けます。`"newConversation": true` を付けると、新しい会話を作ります（両方は 400）。どちらも付けなければ、いちばん新しい会話に続けます（会話が無ければ作ります）。
- 応答は `{"conversation": {...}, "assistant": {...}, "messages": [...]}` で、`messages` はその会話の全部です。続きを送るときは、応答の `conversation.id` を `conversationId` に使います。
- AI に渡る履歴は、続ける会話のものだけです。会話のタイトルは、最初のメッセージから自動で付きます。
- `GET /api/projects/{id}/ai-chat` は、いちばん新しい会話とそのメッセージ（無ければ `"conversation": null`）。`DELETE /api/projects/{id}/ai-chat` は、自分のそのプロジェクトの会話を全部消します。
- `GET /api/projects/{id}/ai-conversations` は会話の一覧（更新の新しい順、最大 100 件）。`GET` / `DELETE /api/projects/{id}/ai-conversations/{cid}` で、1 つの会話を取得・削除します。
- 自分の会話でない ID（無い・別のユーザーのもの・別のプロジェクトのもの）は、どれも 404「会話が見つかりません。」です。
- 会話は 100 件まで、1 つの会話のメッセージは 200 件までで、超えた分は古い順に消えます。

### 提案（#150 / #229 / #272 / #291）

AI は、頼まれたときに、アイテムの操作や列の追加を **提案** します。ツール実行時点ではアイテムや列を変えません。

- アイテムと列の提案の種類は 4 つ（繰り返しルールの提案は別に 3 つ）: `status_change`（アイテム番号と移動先の列）、`description_edit`（アイテム番号と、置き換え後の説明の全文。提案のときの説明 `baseDescription` も持つ）、`item_create`（タイトルと説明。列は常に Todo）、`column_create`（追加する列の名前。`Done`・`Close` と、ある列と同じ名前は提案しない）。
- 提案は回答のメッセージの `proposals` に入り、会話と一緒に保存されます（`GET` で読み直しても残ります）。1 回の質問で 5 件まで。
- アイテムを対象にする提案を作れるのは、呼び出したユーザーが閲覧・編集できる、アーカイブされていない、そのプロジェクトのアイテムだけです。
- 状態は `pending`（未処理）・`applied`（適用済み）・`dismissed`（破棄）。`PATCH /api/projects/{id}/ai-proposals/{pid}` に `{"state": ...}` を送って変えます（遷移は OpenAPI を参照。二重の確保は 409）。
- 画面（#272 / #291）: 応答完了後、その回答の `item_create` と `status_change` の `pending` だけ自動適用します（以前の回答に残る `pending` は適用しません。横断検索をオンにして送った回答の `status_change` は手動のままです）。「元に戻す」は、その回答で適用した分を逆の順にすべて戻します（後から別の列へ移したアイテムは飛ばします）。`description_edit` / `column_create` / 繰り返し提案と、手動の `status_change` は自動適用せず、利用者が「適用」を押したときだけ確保（`applied`）してから既存 API を利用者の権限で呼び、失敗したら `pending` に戻します。説明の編集は、適用の直前に今の説明が `baseDescription` と違えば適用しません。列はそのプロジェクトに追加され、削除できません。破棄は「破棄」ボタンで行います。履歴 GET だけの `pending` は自動適用しません。

アイテム単位の `/api/items/by-number/{number}/ai-chat` は非推奨です（動きは変えていません）。

## 添付の種類と上限

添付（`POST /api/items/by-number/{number}/attachments`）とプロジェクトの AI チャット画像（`POST /api/projects/{id}/ai-chat-images`）は、画像（jpeg・png・gif・webp）、PDF（添付のみ）、動画（`video/mp4`・`video/webm`・`video/quicktime`）を受け付けます。1 ファイルの上限は画像・PDF が 5MiB、動画が 25MiB です（動画は縮小しません）。形式は宣言された Content-Type と先頭バイトの両方で確かめ、一致しなければ 400 です。本文への記法は、動画だけ画像記法のタイトルに `video` を付けます（`![名前](/api/items/by-number/<番号>/attachments/<id>/content "video")`）。動画の配信（`GET …/content`）は `Range` に対応します。動画は本体をメモリに保持して返すため、保持できるのは同時に 8 本まで（添付とチャット動画の合計）で、上限に達したときの `GET …/content` は 503 です。この 2 つの `POST` は、合わせて同時に 1 つの IP から 4 件、サーバー 1 台で 8 件までで、超えると 503 です。`POST /api/items/by-number/{number}/attachments/from-ai-chat-images` は動画（.mp4/.webm/.mov）も対象です。詳しくは `docs/openapi.yaml` を参照してください。

添付と AI チャットの画像・動画は、合わせて 1 人あたり 100MiB までです（添付には、別にプロジェクトごとの 100MiB もあります）。管理者以外が作った、参加中のプロジェクトの分を、アーカイブとゴミ箱のアイテムの分も含めて数えます。超えると 400 です。管理者が追加するときと、管理者が作ったプロジェクトに追加するときは、この上限を見ません。送っていない AI チャットの画像と動画は、1 日たつと消します（次に画像を送るときか、容量が足りないとき）。同じ人の追加が続いて 5 秒待っても順番が来ないと 503 です。`from-ai-chat-images` は、断られた分があっても 200 で、最初に断られた理由を `message` に入れます。

## 題名の取得の上限

リンクの題名（`POST /api/link-previews`）と PR のタイトル（`POST /api/pr-titles` と、アイテムの応答の `prTitles`）を外部へ取りに行くのは、管理者以外は 1 人 1 時間に各 60 回までです。PR のタイトルは、管理者以外の全員の合計でも 1 時間に 1,000 回までです。取ってから 10 分以内の題名を返すだけなら数えません（10 分を過ぎた題名は、返したうえで裏で取り直し、その 1 回を数えます）。超えてもエラーにはなりません。最後に確かめてから 1 時間以内の題名があればそれを返し、無ければ PR は `owner/repo#番号`、リンクは `{ "ok": false }` を返します。

## アイテム番号のタイトル

`GET /api/item-titles?projectId=1&numbers=1,2,3` は、閲覧できる削除されていないアイテムの `{"items":[{"number","title"}]}` を返します（アーカイブ済みを含む）。閲覧できない番号は、存在しない番号と同じく含みません。番号は 100 件までです。画面は本文の `#123` / `ITEM-123` をリンクにするために使います。

## 画面の URL の project

画面の URL の `project` はプロジェクト名です（例: `/items/12?project=scrum-board`）。同名のプロジェクトがある場合と数字だけの名前は ID のままです。ID を指定した URL も開け、名前の形へ置き換わります。ボード、アイテム詳細、解決策、ロードマップは、引けない名前のときに「指定のプロジェクトが見つかりません。」を表示します。名前を変えると、変える前の名前を含む URL は開けなくなります。その名前を別のプロジェクトが使うと、そのプロジェクトを指します。API の `projectId` は ID のままで、変わりません。名前入りの URL を API に使うときは `GET /api/projects` の完全一致で ID にしてください。

## ETag と 304

`GET /api/board`、`/api/board/meta`、`/api/backlog`、`/api/items/{id}`、`/api/items/by-number/{number}` は、応答ボディの SHA-256 を ETag として返し、`If-None-Match` が一致すれば 304 を返す。

- **ボードの版。** DB の 1 行のカウンター `board_revision` が、変更のしるしになる。GET と HEAD と OPTIONS 以外のリクエストは、応答を返す直前と、ハンドラーが戻った直後の 2 回、版を進める。次は進めない（一覧は `revision_bump.go`。表の正は `TestRevisionBumpByStatus`）。
  - 何も書き込む前に決まる応答: 401 / 403 / 429 / 415（全ルート）と、400 / 404 / 409 / 422（書き込みの後にこれらを返さない決まり。書き込みの後の失敗は 5xx にして、5xx は進める。ジョブのルートを除く。次の項目）。
  - ジョブのルート（ゴミ箱の掃除、定期アイテムの実行、週次スプリントの作成、完了アイテムの自動アーカイブ、重複文字の修復）は、複数件を 1 件ずつ書き、途中の失敗で前の分が残るので、400 / 404 / 409 / 422 でも進める。
  - ボード・バックログ・アイテムの応答に出ないルート: AI チャット、リンクのプレビュー、PR タイトルの解決、ログイン系、セッション掃除、ヘッダーメニュー・リストの絞り込み・週報・隠すプロジェクトの保存、性能・カバレッジ・コード行数の記録、API キーの発行と失効。
- **メモ。** 各インスタンスは、閲覧者 ID・パス・クエリごとに、直近に返した ETag とそのときの版を最長 60 秒覚える（最大 1024 件）。`If-None-Match` が覚えている ETag と一致し、版も同じなら、ボディを読まずに 304 を返す。そのとき DB が受ける問い合わせは、認証と版の読み出しだけ。
- **版はボディより先に読む。** 古い版の名前で新しい本文を覚えることはあっても、逆はない。
- **匿名のリクエストはメモを使わない。** 版の読み出しに失敗したときも、従来どおりボディを読んで ETag を比べる。
- **サーバーの起動時と CLI（`import-history`、`rewrite-origins`）の実行後にも、版を 1 つ進める**（`--dry-run` を除く）。サービスの外で DB が変わったときに、古いメモを捨てるため。
- DB を手で書き換えたときは、その後に `UPDATE board_revision SET revision = revision + 1 WHERE id = 1;` を実行する。

## 非規範の curl 例

ブラウザはアプリにログインします。CLI はユーザー API キー（`X-Api-Key` または Bearer）かログイン後の `sb_session` Cookie を使ってください。Basic 認証は廃止しました。

公開設定でもチケットの詳細、添付、ロードマップは認証が必要です。未認証のリクエストには 401 を返します。

### API キーの発行と対象範囲

ログイン後の Cookie を使い、本文に `{"name":"連携用"}` を指定します。平文の `apiKey` は発行応答でのみ取得できます。

- 全プロジェクト用は `POST /api/users/me/api-keys` で発行します。既存キーもこの扱いです。
- プロジェクト限定は `POST /api/users/me/api-keys/projects/{projectId}` で発行します。発行応答と一覧に対象の `projectId` が付きます。
- 一覧は `GET /api/users/me/api-keys`、失効は `DELETE /api/users/me/api-keys/{id}` です。
- 管理者以外は、失効していないキーを 1 人 20 本まで持てます（全プロジェクト用と限定の合計）。超えると、発行は 409（`code` は `api_key_limit`）です。

限定キーは Cookie より優先します。発行者の権限内でボード・バックログの取得、チケットの作成・取得・編集・削除、番号指定のステータス・担当者変更、コメント・添付の操作が可能です。対象の指定は省略でき、アクティブなプロジェクトに関係なくキーの対象が使われます。異なるプロジェクトの指定、対象外との関連付け変更、管理や全体設定など許可対象外の操作には 403 を返します。対象を削除したキーは使えません。

パスワード変更（Cookie 必須。他端末のセッションは無効になり、応答の `Set-Cookie` で新しい `sb_session` が付く）:

```sh
curl --fail-with-body --request POST \
  --header 'Content-Type: application/json' \
  -b 'sb_session=SESSION_ID' \
  --data '{"currentPassword":"old-pass","newPassword":"new-pass-here"}' \
  http://127.0.0.1:4200/api/auth/change-password
```

ステータス変更（Todo から動かすときは `assignee` が必須。自分に当たるものに替える）:

```sh
curl --fail-with-body --request PATCH \
  --header 'Content-Type: application/json' \
  -b 'sb_session=SESSION_ID' \
  --data '{"status":"Doing","assignee":"Claude"}' \
  http://127.0.0.1:4200/api/items/by-number/7/status
```

対応者:

```sh
curl --fail-with-body --request PATCH \
  --header 'Content-Type: application/json' \
  -b 'sb_session=SESSION_ID' \
  --data '{"assignee":"Cursor"}' \
  http://127.0.0.1:4200/api/items/by-number/7/assignee
```

プロジェクトの AI チャット（回答まで待つので `--max-time` を長めに）:

```sh
curl --fail-with-body --max-time 60 --request POST \
  --header 'Content-Type: application/json' \
  -b 'sb_session=SESSION_ID' \
  --data '{"message":"期限が近いアイテムは？"}' \
  http://127.0.0.1:4200/api/projects/1/ai-chat
```

会話を指定して続ける・新しい会話を始める・会話の一覧:

```sh
curl --fail-with-body --max-time 60 --request POST \
  --header 'Content-Type: application/json' \
  -b 'sb_session=SESSION_ID' \
  --data '{"message":"その中で担当が未定のものは？","conversationId":3}' \
  http://127.0.0.1:4200/api/projects/1/ai-chat

curl --fail-with-body --max-time 60 --request POST \
  --header 'Content-Type: application/json' \
  -b 'sb_session=SESSION_ID' \
  --data '{"message":"別の話題です","newConversation":true}' \
  http://127.0.0.1:4200/api/projects/1/ai-chat

curl --fail-with-body -b 'sb_session=SESSION_ID' \
  http://127.0.0.1:4200/api/projects/1/ai-conversations
```

詳細は OpenAPI の各 operation を参照してください。

### GitHub アカウント連携

`GET /api/public-config` の `githubLogin` が `true` のときに使えます。

- `GET /api/auth/github/start?returnUrl=…` は state の Cookie を付けて GitHub の認可画面へ 302 します。
- 本人連携は、ログイン中のセッション Cookie で `GET /api/users/me/github`（`{"linked":…}`）を確認し、`POST /api/users/me/github/start` が返す `url` へ移動します。
- `GET /api/auth/github/callback` は常に 302 です。ログイン成功は `/login`（`returnUrl` があれば付ける）、失敗は `/login?github=failed` か `limited`（`returnUrl` があれば付ける）、連携の結果は `/settings?github=linked`・`conflict`・`failed`・`limited` へ移動します。

### Apple アカウント連携

`GET /api/public-config` の `appleLogin` が `true` のときに使えます。経路と動きは GitHub と同じで、パスとクエリの `github` を `apple` に置き換えます。連携の開始が返す `url` に、アカウントを選ばせる指定はありません。

### X アカウント連携

`GET /api/public-config` の `xLogin` が `true` のときに使えます。経路と動きは GitHub と同じで、パスとクエリの `github` を `x` に置き換えます。連携の開始が返す `url` に、アカウントを選ばせる指定はありません。

### Google アカウント連携

`GET /api/public-config` の `googleClientId` がある場合に Google Identity Services を使用します。各 GET の直後に、応答の `nonce` を指定して取得した Google ID トークンを同じブラウザから `{"idToken":"…"}` として POST します。チャレンジは5分間有効です。失敗時は再取得してください。

- 本人連携にはログイン中のセッション Cookie が必要です。`GET /api/users/me/google` で連携状態を取得し、未連携時だけ `POST /api/users/me/google` を使います。既存の紐付けと競合すると409になります。
- ログイン時は `GET /api/auth/google/challenge` の後に `POST /api/auth/google` を呼びます。連携済みの有効なユーザーにだけセッション Cookie を発行します。未登録の場合は401を返します。
