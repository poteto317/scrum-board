# app.spec.ts の AI チャットのドックのテストを安定させる 実装プラン（#456）

**Goal:** 「marks the body only while the AI chat dock is open」が、遅延読み込みの状態によらず同じ結果になる。
**設計書:** `docs/superpowers/specs/2027-01-02-card456-app-spec-defer-flaky-design.md`
**検証:** `cd frontend && npm test && npm run build`
**知見:** L-7908（読み込みのタイミングに頼らない。指定を外す変異で落ちることを確かめる）

## Task 1: 失敗を毎回起こす

- [x] `frontend/src/app/app.spec.ts` の対象のテストで、`click('.ai-chat-fab-entry')` の後の検証に続けて、次を足す。

```ts
    await f.whenStable();
    f.detectChanges();
    expect(f.nativeElement.querySelector('.ai-chat-fab-body')).not.toBeNull();
    expect(f.nativeElement.querySelector('app-project-ai-chat')).toBeNull();
```

- [x] `cd frontend && npm test` を実行し、このテストが `listProjectAIConversations is not a function` で失敗することを確かめる。

## Task 2: 遅延ブロックを自動で進めない

- [x] 同じファイルの import に `DeferBlockBehavior` を足す（`import { DeferBlockBehavior, TestBed } from '@angular/core/testing';`）。
- [x] `setupApp` の `TestBed.configureTestingModule` に、次を足す。

```ts
    // ドックのチャット（@defer）は描画しない。読み込み済みかで結果が変わり、このモックではチャットが動かない。
    deferBlockBehavior: DeferBlockBehavior.Manual,
```

- [x] `cd frontend && npm test && npm run build` が通ることを確かめる。`app.spec.ts` を含むテストを 5 回繰り返し、毎回通ることも確かめる。
- [x] 指定の行を一時的に外し、対象のテストが失敗することを確かめて戻す。
