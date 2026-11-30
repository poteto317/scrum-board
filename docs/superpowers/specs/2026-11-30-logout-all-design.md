# 全端末ログアウト API 設計

## 背景
#176 でパスワード変更時に他端末セッション無効化済み。#212 は独立操作の専用 API。

## 決めたこと（推奨案採用）
| 項目 | 決定 |
|--|--|
| 経路 | `POST /api/auth/logout-all` |
| 認証 | セッション Cookie 必須（Basic のみ不可。change-password と同型 COOKIE_ONLY） |
| 効果 | 当該ユーザーの **全セッション削除**（呼び出し端末含む） |
| 応答 | 204 + Cookie クリア（logout と同型） |
| 再発行 | **しない**（再ログイン必須） |
| FE | 設定／アカウント画面に「すべての端末からログアウト」ボタン（既存設定画面があれば） |

## 実装
1. handler `logoutAll` → `DeleteSessionsForUser` + clearCookie
2. OpenAPI
3. 試験: 2 セッション → logout-all → 両方無効、401 without cookie
4. FE（あれば）

## 知見
L-901 副経路認証（Cookie only）
