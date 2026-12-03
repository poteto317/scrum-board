# #286 設定のパスワード変更ボタン CSS

## 問題
設定画面の「パスワードを変更」送信ボタンに `.primary` が無く、グローバルの装飾付きボタンと見た目が揃わない（未スタイルに見える）。

## 方針
- `settings.html` の password フォーム submit に `class="primary"` を付ける（他の設定アクションと同じ系統）。
- CSS 新規クラスは作らない。`styles.css` の既存 `.primary` を使う。
- logout-all は現状どおり `.secondary`。

## 非ゴール
パスワード API・文言・フォーム検証の変更。

## 完了条件
設定のパスワード変更ボタンが他の primary ボタンと同系統の見た目になる。`settings.spec.ts` の既存パスワード節テストで `.primary` を 1 断言固定する（E2E は置かない）。
