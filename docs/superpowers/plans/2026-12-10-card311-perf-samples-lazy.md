# #311 perf samples lazy — プラン

設計: `docs/superpowers/specs/2026-12-10-card311-perf-samples-lazy-design.md`

知見: #306 / L-037（空配列キーは残す）

## タスク

### BE

- [x] `PerfRecord` に `SampleCount` / `MedianMsAvg`（json）。create でもセット
- [x] `ListPerfRecords`: samples_json は SELECT+decode のまま。応答は `Samples=[]` + count + **Math.round 平均**
- [x] `GetPerfRecord` + `GET /api/perf-records/{id}`（フル samples）
- [x] memory repo / handler / repo テスト
- [x] OpenAPI（list description・フィールド追加。create/detail の minItems 維持）

### FE

- [x] api: types + `getPerfRecord`
- [x] 件数列は `sampleCount`。chart は `medianMsAvg` 優先
- [x] `ensureSamples(id)`: sampleCount>0 かつ samples.length===0 のとき GET。id+generation。未取得中は展開表を出さない
- [x] 展開・比較選択で ensure。切替で世代破棄
- [x] tests

## コミット

1. BE + OpenAPI
2. FE
