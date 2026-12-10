# #311 perf-records 一覧の samples 遅延取得

- 親: #299 / 類似: #306 coverage packages 遅延
- 日付: 2026-12-10

## 決めたこと

| 面 | samples | sampleCount | medianMsAvg |
| --- | --- | --- | --- |
| 一覧 GET | 常に `[]`（キーは残す） | `len` | samples の medianMs を **Math.round 平均**（グラフ用） |
| 詳細 GET | フル（1件以上） | `len` | 同上 |
| 作成応答 | フル | `len` | 同上 |

- 新設 `GET /api/perf-records/{id}?projectId=`
- 一覧は samples 本体を載せない。実装は decode して count/avg を埋め `Samples=[]`（DB の JSON 読取は残る。SELECT 省略は非目標）
- FE 件数表示は **`sampleCount`**（`samples.length` に依存しない）
- FE `ensureSamples`: 展開・比較選択で詳細 GET。未取得中は展開表に空 samples を出さない（loading）。要求 id + generation で古い応答を捨てる（比較2件・切替クリア含む）
- chart は `medianMsAvg` 優先（無ければ samples から平均）
- OpenAPI: `sampleCount` / `medianMsAvg` 追加。list description で「list の samples は常に空」。create/detail の samples `minItems: 1` は維持（list は description で例外）
- 不正 JSON: 一覧 decode 失敗は行ごと失敗（既存）。詳細も同様。件数式だけの非対称は今回なし（decode する）

## 非目標

- samples_json を SELECT しない最適化（要永続 avg）
- ページング変更
