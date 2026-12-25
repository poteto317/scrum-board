# コメントの「投稿」ボタンの見た目を整える（#410）実装プラン

**Goal:** コメントの「投稿」と、編集中の「保存」を、アプリのほかの主なボタンと同じ見た目にする。

**設計書:** `docs/superpowers/specs/2026-12-25-card410-comment-submit-button-design.md`

**守ること:** 文言、並び、押せる条件、送信の動きは変えない。CSS は足さない。コミットは commit-ja の手順まで行わない。

## Task 1: クラスを付ける

- 変更: `frontend/src/app/item-comments.html`
- テスト: `frontend/src/app/item-comments.spec.ts`

- [ ] 失敗するテストを書く（`describe('ItemComments')` の中。`setup` などの用意は、近くの「rolls back edit on failure and restores on cancel」に合わせる）

```ts
it('shows the buttons that send a comment as primary ones', () => {
  const f = setup({ listComments: vi.fn(() => of({ comments: [c1], nextBefore: 0 })) });
  const text = (selector: string) =>
    [...f.nativeElement.querySelectorAll(selector)].map((b) => b.textContent.trim());
  expect(text('button.primary')).toEqual(['投稿']);
  f.componentInstance.startEdit(c1);
  f.detectChanges();
  expect(text('button.primary')).toEqual(['保存', '投稿']);
});
```

- [ ] 落ちることを確かめる: `cd frontend && npx ng test --watch=false --include src/app/item-comments.spec.ts`
- [ ] 「保存」の `<button type="button"` と、「投稿」の `<button type="submit"` に `class="primary"` を足す
- [ ] テストが通ることを確かめる

## Task 2: 画面で見る

- [ ] 使い捨ての環境で、幅の広い画面と携帯の幅のそれぞれで、「投稿」と「添付」、「保存」と「キャンセル」の高さ・角・文字がそろうこと、並び順が変わらないこと、`primary` の色が出ること、押せない間は薄くなることを見る
- [ ] 見た結果を `docs/verification.md` に #410 の節として書く
- [ ] フロントエンドの全件（`npm test`）と、本番用のビルド（`npm run build`）を通す
