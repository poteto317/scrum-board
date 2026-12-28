# #440 モデル選択と設定からの OpenAI 鍵保存

[設計](../specs/2026-12-28-card440-chat-models-design.md) に沿い、下記の各項目は失敗するテストを書き、実装後に同じテストで確認する。既存の利用枠と送信先の案内を維持する。

- [ ] backend/internal/kanban の ai_project_chat_models と ai_project_chat_post に provider と model の組での照合を追加する。各社の複数候補、既定、空・未知・不一致と利用枠を消費しない拒否をテストする（L-049）。
- [ ] backend/cmd/server/wiring.go で従来の各社の既定に追加モデルを連結する。空欄、重複、鍵なし、並び順を確認する。既存のチャット以外の利用モデルを変えない。
- [ ] 既存 Google API ライブラリで専用 Secret Manager の latest から読み、保存はバージョン追加のみ行う。環境の鍵との優先順位を固定する。GET /api/ai/credits に管理者向け保存可否を加える。PUT /api/ai/openai-key は管理者セッション・同一オリジン・JSON 限定。入力長、未設定、権限不足、秘密の応答混入、更新後の再読込と障害時の Claude 継続を偽ストアで検証する。
- [ ] frontend/src/app の project-ai-chat と送信キューで選択した組を固定し、一覧と利用者ごとに復元する。1件表示、両社の選択、旧設定、消失・復帰、Todo、送信先表示を確認する（L-458）。
- [ ] 設定に管理者用の共通鍵入力を追加する。成功・失敗時の消去、連打防止、利用状態の再取得、利用者切替、課金の案内、未準備時の表示を確認する。
- [ ] docs/openapi.yaml とルート検査を更新する。scripts/deploy-gcp.sh の環境引継ぎと README の初期準備を揃え、秘密値を含めず検査する。
- [ ] 一覧の全候補で代替クライアントへの送信先を確認する。取得後に消えたモデルは外部送信・利用枠の消費なしに拒否し、再選択の案内を検証する。
- [ ] MySQL 付き Go 全件、vet、build、Angular テストとビルド、API経路の照合を行い、レビューを経て責務別にコミットする。最新 main に rebase し scripts/security-checks.sh の成功後にマージする。実鍵の入力・有料呼び出しは行わない。
