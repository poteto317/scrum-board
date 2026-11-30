# パスワード強制定期変更 設計

## 背景
#176 で本人変更 API あり。#213 は一定期間ごとの強制とログイン時誘導。

## 決めたこと（推奨案）
| 項目 | 決定 |
|--|--|
| 期間 | ボード設定 `passwordMaxAgeDays`（整数、**0=無効**、既定 **90**） |
| 基準 | `users.password_changed_at`（UTC）。初回 migrate は `created_at` または NOW |
| 判定 | `now - password_changed_at >= maxAge` なら期限切れ（maxAge>0） |
| API | `UserPublic` に `passwordExpired: bool`（サーバ計算）。設定 GET/PATCH に maxAge |
| ログイン | 成功は通常どおり。FE が expired なら設定のパスワード変更へ誘導 |
| 強制 | FE: expired 中は `/settings`（パスワード）と logout/logout-all / change-password API 以外をガード |
| 変更成功 | password_changed_at 更新 → expired 解除 |

## やらない
- メール通知、猶予期間ダイアログ、管理者によるユーザー個別期限

## 実装
1. DDL + migrate + ChangeOwnPassword で stamp
2. BoardSettings passwordMaxAgeDays
3. me/login Public に passwordExpired
4. FE guard + settings 表示
