# アイテム詳細 poll の board/meta ETag 設計
## 決めたこと
live refresh の forkJoin 内 `fetchBoardMeta` を `resolveBoardMetaConditional` + ローカル ETag に置き換え。304 時は既存 columns を維持。初回 load は unconditional のまま可。
