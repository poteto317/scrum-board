# ログアウト Clear-Site-Data 設計
## 決めたこと
`POST /api/auth/logout` と `logout-all` の成功応答に `Clear-Site-Data: "cache"` を付ける（cookies は付けない＝既存 Cookie 削除と衝突回避）。
