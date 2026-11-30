# 週報ページ設計

## 決めたこと（推奨案）
| 項目 | 決定 |
|--|--|
| 単位 | ボード横断（プロジェクト非依存）1 ページ `/weekly-report` |
| 内容 | 期間（週）、やったこと / 次週 / 困りごと の3欄 |
| 保存 | DB `weekly_reports`（user_id, week_start, fields, updated_at）。ユーザーごと |
| 入力補助 | 期間内に自分が更新した Done アイテムのタイトルを候補として表示（任意挿入） |
| 出力 | Markdown ダウンロード |

## API
- GET/PUT `/api/weekly-reports?weekStart=YYYY-MM-DD`
- GET `/api/weekly-reports/suggestions?weekStart=`（Done 候補）

## FE
- ナビに「週報」リンク
- フォーム + 候補チップ + MD ダウンロード
