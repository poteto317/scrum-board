# URL のプロジェクト名化 Implementation Plan（#377）

**Goal:** 画面とコピーする URL の `?project=<ID>` をプロジェクト名にし、外部ツールも読めるようにする。
**Architecture:** アプリ内部は ID のまま。URL との境界（`UrlSerializer`、URL を文字列で組み立てる箇所）だけで変換する。
**Spec:** `docs/superpowers/specs/2026-12-23-card377-project-name-in-url-design.md`

各タスクは、失敗するテスト → 実装 → 通過の順で行う。コマンドは `cd frontend && npm test -- --watch=false`、`npm run build`。パスは `frontend/src/app/`。

## Task 1: 変換（`project-url-names.ts`）
- `export const urlProjects = signal<readonly {id:number;name:string}[]>([])`
- `projectUrlValue(id: number, list = urlProjects()): string` 使える名前（非空、`^\d+$` でない、完全一致の同名が無い）なら名前、他は `String(id)`。
- `projectIdUrlValue(value: string, list = urlProjects()): string` 使える名前に一致すれば ID の文字列、他は `value` のまま。
- テスト: 同名、数字名、空白・`&#%`・日本語、未知の名前、空の一覧。

## Task 2: serializer（`project-url-serializer.ts`）
- `class ProjectUrlSerializer extends DefaultUrlSerializer`。`parse` は `queryParams['project']` が文字列のとき `projectIdUrlValue`、`serialize` は数字の文字列のとき `projectUrlValue`（元の tree は書き換えず複製する）。配列（重複キー）はそのまま。
- `app.config.ts` に `{ provide: UrlSerializer, useClass: ProjectUrlSerializer }`。
- テスト: 往復、他の query と fragment の維持、重複キー、`returnUrl` はそのまま。

## Task 3: 文字列で URL を組み立てる箇所
- `item-link.ts`: `?project=${encodeURIComponent(projectUrlValue(projectId))}`。
- `roadmap.ts` の `shareUrl()` も同じ。
- テスト: 名前あり、エンコード、一覧なしは ID（既存テストは変えない）。

## Task 4: 一覧の反映とアドレスバー（`project-url-sync.ts`、`app.ts`）
- `syncProjectUrl(router, location)`: `router.navigated` でないか遷移中なら何もしない。`router.parseUrl(router.url)` を serialize し直した `next` を作る。Router 内部の値 `router.routerState.snapshot.root.queryParams['project']` が数字でなく、`router.parseUrl(router.url)` の `project` が数字なら `router.navigateByUrl(next, {replaceUrl:true})`（`router.url` は getter で、文字列からは内部の値を区別できない）。テストで内部の値が ID になることを確かめる。それ以外で `location.path(true) !== next` なら `location.replaceState(next, '', location.getState())`。
- `app.ts`: `effect` で `urlProjects.set(projectSession.projects())` の後、`untracked` で `syncProjectUrl`。
- テスト: 取得で置き換え、改名、引けなかった名前が引けるようになる、遷移中は触らない。

## Task 5: 名前入り URL を直接開く（`auth.guard.ts`、`project-url-resolve.ts`）
- `resolveProjectUrl(url): Observable<true | UrlTree>`: `parseUrl(url)` の `project` が 1 つの数字でない文字列のときだけ `api.listProjects()` を読み `urlProjects.set`。再 `parseUrl(url)` で数字になれば その UrlTree、ならなければ `true`。取得失敗は `true`。`state.url` は serialize 済みの文字列（名前のまま）である。
- `authGuard` はログイン確認後に `switchMap` でこれを返す（パスワード期限切れの移動が先）。
- テスト: 引ける、引けない（移さない）、失敗、数字・なしは API を呼ばない、未ログイン。

## Task 6: 読み手
- `recent-pages.ts`: `getAll('project').map(v => projectIdUrlValue(v))` を照合に使う。
- `item-detail.ts`、`item-solution.ts`、`roadmap.ts`: `query` の `project` があって `parseProjectQueryParam` が `invalid` のとき、読み込まず `PROJECT_QUERY_NOT_FOUND` を表示する。
- テスト: 各画面の引けない名前で API を呼ばず表示、最近のページが名前入り URL でも記録される。

## Task 7: 文書
- `docs/api.md` に画面 URL の `project` の規則と、API の `projectId` は不変と書く。

## Task 8: 外部ツール（リポジトリの外）
- dev-flow-kit `scripts/scrum-board/board_session.py`: `resolve_project(base, value, get) -> (id, name)`。`next-todo.py` の `parse_args_url` はキーがあるのに ID にできなければ失敗。結果に `projectName`。`scripts/README.md`、URL の形を書くコマンドとスキルの文書に名前の形を足す。テストは `python3 -I -m unittest`（スタブの get）。
- `~/.gemini/config/skills/scrum-board/scripts/scrum-board.sh`: query の `project(Id)?=` をキーの有無で判定し、値をパーセントデコードして数字でなければ `/api/projects` で引く。失敗は終了コードを非 0。解決した ID と名前を stderr に出す。`SKILL.md` を更新。
- 確認: 本番の読み取り（`get`）で名前入り URL と ID の URL が同じカードを返し、未知の名前が失敗すること。

## 共通の注意（Task 1〜6 に優先する）
- 「引けない」の判定は `query.getAll('project')`（重複キーを含む）を `parseProjectQueryParam` に渡す。
- 詳細と解決策は「引けない」フラグを持ち、ライブ更新の `enabled` を false にする（アクティブなプロジェクトの同番号で上書きしない）。テストは時間を進めても API を呼ばないことを確かめる。
- ロードマップは `route.queryParamMap` を購読して、判定と読み込みをやり直す（query だけの再遷移はコンポーネントを再利用する）。プロジェクト切替の読み直しではフラグを解除する。
- `app.ts` の effect は `router.currentNavigation()` も追跡し、遷移の終了で再実行する。宣言は deep link と最近のページの effect より前。破棄時に `urlProjects.set([])`。
- `@angular/build:unit-test` は `isolate: false`。`urlProjects` を書く spec と、ID を期待する spec は空に戻す。
- `resolveProjectUrl(url, api, router)` は引数で受ける（`switchMap` 内で `inject` しない）。
