# パスワード変更監査ログ 設計

## 背景
#176 で slog の security audit は出るが永続化・画面はない。#214。

## 決めたこと（推奨案）
| 項目 | 決定 |
|--|--|
| 保存 | テーブル `security_audit_events` |
| 対象イベント | 当面 **`auth.password_change` のみ**（本人変更・管理者によるパスワード更新） |
| 列 | id, created_at, event, outcome, actor_user_id, target_user_id, client_ip, detail JSON（password_changed 等、秘密なし） |
| API | `GET /api/security-audit?limit=` admin のみ。新しいものから |
| 画面 | 設定（admin）に一覧 |
| 既存 slog | 併用継続（Cloud Logging） |

## 実装
1. DDL + repo Insert/List
2. ChangeOwnPassword / admin UpdateUser password 成功時 Insert
3. OpenAPI + FE
