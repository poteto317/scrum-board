# AIチャット専用画面の左メニュー非表示 実装プラン

**Spec:** `docs/superpowers/specs/2026-12-22-card374-ai-chat-page-without-sidebar-design.md`

### Task 1

**Files:** `frontend/src/app/{ai-chat-target.ts,app.ts,app.html,ai-chat-page.css,app.spec.ts,ai-chat-target.spec.ts}`

- [ ] `app.spec.ts` の `describe('App header and sidebar')` に、`/ai-chat` でサイドバーが無く、`/login` を経ずに `/` へ戻ると出るテスト（どちらでも `.app-main` があることも確かめる）を足し、失敗を確認する。
- [ ] `ai-chat-target.ts` に `isAiChatPageRoute(url)` を置き、`isAiChatRoute` のパス整形と共有する。`app.ts` に `showSidebar = computed(() => !isAiChatPageRoute(this.routeUrl()))` を足す。
- [ ] `app.html` の `aside` を `@if (showSidebar()) { … }` で囲む。
- [ ] 最初の遷移の前に URL が `/ai-chat` でもサイドバーが出ないテストを足し、`routeUrl` の初期値と `ngOnInit` の設定を、どちらも `this.location.path() || this.router.url` にする。テストは `detectChanges` の後、遷移を始めない状態で確かめる。`setupApp` には URL の差し込み口が無いので、`setupAppAtUrl` と同じ形で組み、`createComponent` の前に `TestBed.inject(Location).go('/ai-chat')` を呼ぶ。
- [ ] `ai-chat-page.css`: `.ai-chat-page` を `padding: 1rem 1rem 1.5rem;` にし、`.ai-chat-page-header` の `padding-left` を消す。コメントも直す。
- [ ] `npm test`、`npm run build`、`node scripts/check-dialog-modal-open-css.mjs`。
