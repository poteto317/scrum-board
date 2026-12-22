# プロジェクト画面の操作ボタンの高さ 実装プラン

対象: `frontend/src/app/projects.html` / `projects.css` / `projects.spec.ts`

1. `projects.spec.ts` に、`http://` の URL を保存して入力エラーが出たとき `.project-row > .project-repo-error` が 1 件あるテストを足し、失敗を確認する。
2. `projects.html`: `@if (repoErrors()[project.id]; as err)` のブロックを `.project-main` の中から `.project-actions` の後へ移す。
3. `projects.css`: `.project-actions` に `align-self: flex-end`、`.project-repo-error` に `flex-basis: 100%` と `padding-left: calc(1.5rem + 0.75rem)`、`.drag-handle` に `width: 1.5rem` を足す。
4. `cd frontend && npm test -- --watch=false && npm run build`。
5. 別ポートのモック API と、それを向く proxy 設定の `ng serve`（別ポート）を立て、実ブラウザで 「保存」と操作ボタンの位置を `getBoundingClientRect` で比べる（通常時と入力エラー表示時）。
