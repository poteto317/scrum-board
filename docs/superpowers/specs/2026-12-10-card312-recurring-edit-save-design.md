# #312 繰り返しルール編集保存が反映されない — 設計

## 問題

繰り返し画面でルールを編集して保存すると API は 200 で永続化するが、一覧表示が古いまま残ることがある。

## 原因

`RecurringSession.patch` は成功時に `rules()` へのローカル merge のみ行う。

1. **進行中 GET の上書き**: `fetchList` は `loadGeneration` だけを見る。`patch` は `mutateGeneration` しか上げないため、PATCH 前に始まった GET が PATCH merge より後に完了すると、古いスナップショットで一覧を上書きする。
2. **`rules() === null` の空振り**: create は null 時に `fetchList()` するが、patch は #141 で意図的に merge-only のまま。null（読込失敗後など）で編集→保存すると merge がスキップされ、ダイアログだけ閉じる。

## 方針

参照を分けて揃える。

- **非 null**: `LabelsSession.update` と同型 — merge の前に `loadGeneration++` と `loading.set(false)`。`loadGeneration++` が古い GET の next/finalize を無効化し、`loading.set(false)` は無効化された finalize がスピナーを下げないための補完。
- **null**: `RecurringSession.create` と同型 — `fetchList()` で再取得（merge しない）。
- delete も同型の空振り・競合があるが、本カードの受け入れは「編集→保存→再表示で反映」なので **patch のみ**。delete は範囲外（別カード可）。

## 非目標

- バックエンド PATCH 契約の変更
- ダイアログ UI・フォーム検証の変更
- delete の null 再取得 / loadGeneration 無効化
- AI チャット経由の enabled 切替と RecurringSession の同期
- create の進行中 GET 上書き修正

## 受け入れ

1. 一覧表示中に編集→保存すると、閉じた直後の一覧が PATCH 応答の内容になる（`loading()===false`）。
2. 進行中の一覧 GET があっても、PATCH 成功後に古い GET で一覧が巻き戻らない。古い GET flush 後も `loading()===false` かつ PATCH 後の行が残る。
3. `rules()` が null のとき PATCH 成功後に再 GET し、その結果が一覧になる。再 GET 失敗時は既存どおり `rules===null` と `loadError`（PATCH は成功済みなので editor は閉じたまま。#141 create と同型）。
4. プロジェクト切替で invalidate された世代の遅延 PATCH は merge も再 GET も起こさない。切替 GET の body が `rules()` に入り、`onSettled` は 1 回。
