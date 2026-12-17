# カード 341 実装プラン: 全ボード JSON を条件付き取得にする

設計書: `docs/superpowers/specs/2026-12-18-card341-avoid-full-board-refetch-design.md`。気をつける知見: ETag と本文を 1 組で持つ、`clear()` と世代（別ユーザーの本文を返さない・古い取得を保存しない）、呼び出し側が書き換えられる参照を共有しない、テストは `If-None-Match` の有無を `HttpTestingController` で読む（毎回 200 でも通る形にしない）、root サービスの状態をテスト間で持ち越さない。

検証: `cd frontend && npm test -- --watch=false` と `npm run build`。

## Task 0: ベースライン

- [ ] `cd frontend && npm test -- --watch=false` を実行し、結果（件数、失敗の名前）を控える。（実測: 177 ファイル・2254 テスト通過、失敗 0。）

## Task 1: BoardConditionalFetcher

- [ ] 先に `board-conditional-fetcher.spec.ts` を書き（Api は `boardConditional: vi.fn()` を持つモック。`(projectId, etag) => of({ status: 'ok', etag, body })` と `of({ status: 'notModified', etag })` を順に返し、`toHaveBeenNthCalledWith(2, projectId, 'etag-1')` で 2 回目の ETag を確かめる。fetcher 単体は HttpTestingController を使わない。`Object.freeze` した本文でも動く）、赤を確認する（ファイルが無いので import で失敗）。内容: 組（ETag と本文）の保持と、2 回目の `If-None-Match`、304 で保存済みの本文を `notModified: true` で返す、ETag が空なら保持しない、`boardConditional` を持たない Api への後退、`clear()` 前に始まった応答を保存しない、`fetch()` を呼んだあと `clear()` してから購読しても古い ETag を送らない、304 で組が無いときの `If-None-Match` なしの再取得、A → `clear()` → B → `clear()` → A の順序（前の ETag を送らない）、古い応答が後から保存されても次が 200 で直る。各テストは `TestBed` を作り直し、root サービスの状態を持ち越さない。
- [ ] `board-conditional-fetcher.ts` を実装する: `@Injectable({ providedIn: 'root' })`、`fetch(api, projectId?)`（`defer` で包み、ETag と `epoch` は購読の時点で取る。戻り値は `{ board, etag, notModified }`、`board` は浅い `Readonly`）、`clear()`（`epoch` を進める）。キーは `etagFetchKey`。
- [ ] テストが通る。

## Task 2: 3 経路と配線

- [ ] 先にテストを足して赤を確認する。
  - `favorites-session.spec.ts` と `sprint-detail.spec.ts`: 設計書の決めたこと 9 の (a)〜(d)。既存のモックの describe は触らず、実 `Api` と `provideHttpClient()`／`provideHttpClientTesting()` の describe を足す（`auth-session.spec.ts` に倣う。sprint-detail は `ActivatedRoute` と `AuthSession` を用意し、`/api/board` だけを `expectOne` して、スプリントの GET は別にフラッシュする）。favorites は `projectId` なしのまま（URL に `projectId` が付かないことも確かめる）。`reloadSprint` は、書き込みのあと古い ETag で 200 になり候補が更新される。
  - `project-board-cache.spec.ts`: `refreshOthers(api, fetcher, activeId, ids)` の新しい形に既存の呼び出しを合わせ、2 回目が `If-None-Match` つき（上のモックで確かめる）、304 かつ `snapshotEtag` が一致すれば `revision()` が進まず、記録が無ければ書く、別の経路で組が更新され snapshot が古いとき（組 S1・snapshot S0）の 304 は snapshot を S1 に書き直す、prefetch・`putBoard` のあとは `snapshotEtag` が捨てられ次の refresh が書き直す、refresh の取得中に `putBoard` で世代が進むと 304 でも書き換えず `revision()` も進まない。`refreshOthers` を呼ぶ 12 行（L177〜273 付近）をすべて新しい形にし、各テストで `new BoardConditionalFetcher()` を作る（モジュール共通の `const` にしない）。
  - `auth-session.spec.ts`: 実 HTTP で 1 回取得 → `clearSubject()` → 次の GET に `If-None-Match` が付かない。`vi.spyOn(fetcher, 'clear')` で呼び出しも確かめる。`clearSubject()` を通らずにユーザーが変わる経路が無いことを `grep -n "clearSubject\|projectBoardCache.clear" frontend/src/app/*.ts` で確かめる。
  - 既存のスペックの `api.board` だけを持つ Api のモックは `resolveBoardConditional` の後退で動く。動かないものだけ直す。
- [ ] `FavoritesSession`・`SprintDetail`・`ProjectBoardCache` を替える。`SprintDetail` の `forkJoin` 3 か所（`load`・`reloadForProjectSwitch`・`reloadSprint`）は `{ sprint, fetched }` に直し、`fetched.board.items` を使う。`ProjectBoardCache` の書き込みは `writeBoardSnapshot` の 1 か所に集め、`snapshotEtag` を記録・破棄する。`AuthSession.clearSubject()` に `fetcher.clear()` を足す（`ProjectBoardCache` は fetcher を注入せず、`refreshOthers` の引数で受け、`project-switcher.ts` が注入して渡す）。`grep -n "sort(\|\.items\s*=\|\.push(" frontend/src/app/sprint-detail.ts frontend/src/app/sprint-detail-helpers.ts` で、取得した `items` を書き換える箇所が無いことを確かめ、あればその箇所に浅いコピーを渡す。`applyLoaded` は今までの型のまま（浅い `Readonly` の限界を設計書に書いた）。
- [ ] `npm test -- --watch=false` が通り、失敗の一覧が Task 0 と同じ。`npm run build` が通る。

## Task 3: 文書

- [ ] `docs/verification.md` に、既存の #340 の節の見出し・箇条書きの形に倣って確認項目（3 経路が 2 回目から 304、`clear()` で別ユーザーの本文を返さない、200 のときの転送量は変わらない、bump の失敗・DB の直接編集では最大 60 秒古くなり得る、実プロジェクトでの計測は未実施、ボード画面と favorites の同じ GET が 2 本並ぶ点は残る、重なった取得の 1 本化と favorites の `activeId` 明示は別カードの候補）を足す。

## Task 4: 検証と変異

- [ ] 変異で、新しいテストが落ちることを確かめる（確かめたら戻す）。実施した一覧は `docs/verification.md` の #341 の節に書く。
- [ ] `npm run build`、`git status` で自分のファイルだけであること。`auth-session.spec.ts` の既存の `clearSubject` のテスト（L59 付近）が実 `AuthSession` か `useValue` かを確認し、fetcher の注入が増えても通ること。
