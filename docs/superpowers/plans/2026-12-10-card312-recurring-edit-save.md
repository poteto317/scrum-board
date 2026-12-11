# #312 実装プラン

## Goal

編集保存後に繰り返しルール一覧がサーバ結果を反映する。進行中 GET による巻き戻しと `rules()===null` 時の空振りを直す。

## 変更

### 1. テスト（先に赤）

`frontend/src/app/recurring-session.spec.ts`

- **非 null の一覧**を先に置き、進行中 GET のあいだに patch 成功 → 古い GET flush 後も patched 名が残り `loading()===false`（初期 null だと再 GET 分岐になり受け入れ2を踏まない）。
- `rules()` が null のとき patch 成功後に GET が走り、body が `rules()` になり `loadError===''`・`loading===false`。
- 再 GET 失敗時は `rules===null` と `loadError`（create の既存テスト同型）。
- `reloadForProjectSwitch` で `rules` が null になったあと、**切替 GET を flush する前**に遅延 patch を flush → 追加 GET なし・`onSettled` 1 回・入るのは切替 GET の body だけ。

`frontend/src/app/recurring.spec.ts`（任意・短く）

- 既存ルールを編集→保存し、一覧テキストが新しい name/title になる。

### 2. 実装

`frontend/src/app/recurring-session.ts` の `patch` tap（外側の `++mutateGeneration` は維持。Labels に合わせて消さない）:

```ts
if (generation !== this.mutateGeneration) return;
const cur = this.rules();
if (cur !== null) {
  const next = cur.some((r) => r.id === updated.id)
    ? withPatchedRule(cur, updated)
    : withCreatedRule(cur, updated); // id 欠落時に世代だけ進めて行が消えたままになるのを防ぐ
  this.loadGeneration++;
  this.loading.set(false);
  this.rules.set(next);
} else {
  this.fetchList();
}
```

create コメントを「patch の null は再 GET、delete は merge-only」に更新。delete 本体は触らない。

### 3. 検証

- `npx ng test --watch=false --include src/app/recurring-session.spec.ts`
- 必要なら `recurring.spec.ts`
- `npm run build`（または既存の短い FE 検証）

## タスク

- [ ] セッション仕様テストを追加（赤）
- [ ] `patch` を LabelsSession 同型に修正（緑）
- [ ] コンポーネントの編集反映テスト（任意）
- [ ] 設計・プランをコミットに含める
