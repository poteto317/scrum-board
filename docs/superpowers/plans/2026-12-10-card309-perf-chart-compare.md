# #309 perf 推移・比較 — 実装プラン

設計: `docs/superpowers/specs/2026-12-10-card309-perf-chart-compare-design.md`

## タスク

### 1. 純関数 + テスト

- [x] `perf-chart.ts`: `buildPerfChartModel` — samples の medianMs 平均を `Math.round`、createdAt+id 昇順、Y=0..max、0件 null、1点は点/2点以上 polyline
- [x] `perf-compare.ts`: `buildPerfCompare(a,b)` — 呼び出し側で A=古い/B=新しい。キー path+method（method `''`）、欠測「—」、重複先勝ち、Δ=B−A（両側ある行のみ数値）
- [x] 各 `*.spec.ts`

### 2. PerfPage UI

- [x] `chart` computed: `!loading && !error && activeId!=null && items.length` のときだけ model
- [x] `selectedIds`（最大2）、toggle で3件目無視、aria「比較は2件まで」
- [x] `compare` computed: 2件選ばれたら古い=A 新しい=B で `buildPerfCompare`
- [x] 削除成功 next（世代一致）で当該 id のみ外す。切替 reload 開始で selected 全クリア
- [x] html/css: グラフ・比較表・チェック列。展開 `colspan` を列数に合わせる
- [x] `perf.spec.ts`: グラフ、2選択比較、3件目無視、aria、削除解除、切替クリア、展開維持

### 3. 検証

- [x] FE 対象 spec / プロジェクト既定テスト

## コミット責務

1. perf-chart / perf-compare 純関数とテスト
2. PerfPage 配線・UI・ページテスト
