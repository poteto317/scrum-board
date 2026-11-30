# 設計: Basic 認証の成功時 bcrypt キャッシュ（#186）

## 問題

Cookie 無しのリクエストは毎回 `verifyCredentials` → bcrypt（コスト 10）。MCP は全 API に Basic を付け Cookie を使わないため、ツール 1 回で複数 API があると CPU が積む。

## 方針（採用）

**照合成功した組をプロセス内メモリに短時間覚える**（カード改善案の前者）。MCP 側の Cookie 使い回しは今回スコープ外（クライアント変更・セッション寿命の別設計が要る）。

試行回数制限（#170）は既に `basicAttempts` で入っている。本変更は成功パスの bcrypt 回数だけを減らす。失敗・ロック経路は現状どおり。

## フロー（順序固定）

`verifyCredentials` 内の順序:

1. **Allow**（ロックなら lookup / キャッシュ / compare 一切なし → `credentialLocked`）
2. **lookup**（`GetUserByLoginName`）
3. **成功キャッシュ照会**（下記ヒット条件）
4. ミス時のみ **1 回 compare**（欠損・無効・lookup エラーは既存どおり dummy hash。**拒否系と初回成功では短絡しない**＝L-085。成功キャッシュヒット時だけ compare 0 回）
5. 失敗なら `RecordFailure`、成功なら `RecordSuccess`（キャッシュヒット時も Success。L-1028: Success は loginKey+IP の失敗記録をクリア）
6. 成功かつミス経路だったときだけキャッシュへ書く

## キャッシュ

- キー: `loginKey`（小文字）+ 平文パスワードの SHA-256（**平文は保持しない**）
- 値: 受理時点の DB password hash、`expiresAt`
- ヒット条件（すべて）: TTL 内、lookup 成功、`!Disabled`、DB の現在 hash == キャッシュの hash
- TTL: **5 分**（定数。テストで短縮可）
- 上限: **1024** エントリ。超過時は期限切れ優先、足りなければ挿入順で捨てる
- 失敗・ロック: 書かない
- 保持データのリスク: プロセスメモリに bcrypt hash とパスワードの SHA-256 が残る。ディスクへは出さない。漏えい面は実行中メモリと同じ脅威モデル。TTL・件数上限で滞留を抑える

## ヒットしなかった／拒否するとき

キャッシュを使わず **既存の compare 1 回**に進む（Disabled・削除／lookup 失敗・hash 不一致・TTL 切れ・別パスワード）。観測（失敗監査・RecordFailure）は現行と同じ。

## 即時反映（無効化）

| 変化 | 結果 |
|------|------|
| パスワード変更（hash 更新） | hash 不一致 → 再 bcrypt |
| 無効化（Disabled） | ヒット不可 → dummy compare → 拒否（エントリは残してよい） |
| 再有効化（同一パスワード・TTL 内） | 残エントリがあればヒット可（bcrypt 省略）。無効化**中**の受理はしない |
| 削除／lookup 失敗 | ヒット不可 → dummy compare → 拒否 |
| 試行ロック | Allow で拒否（キャッシュ未参照） |

## 完了条件（受入）

- MCP 相当の連続 Basic で、同一資格情報の **2 回目以降は bcrypt（`checkPassword`）を呼ばない**
- パスワード変更・削除（lookup 失敗）のあと、旧キャッシュでは **受理しない**。無効化**中**も受理しない（再有効化後の同一パスワード TTL 内ヒットは可）
- ロック中はキャッシュ有無に関わらず **lookup/compare なし**
- OpenAPI / MCP クライアントは変更しない

## 境界・非目標

- プロセス内のみ（レプリカ間共有なし）
- `verifyCredentials` 共有のためフォーム login も副次でキャッシュ対象になるが、**今回の受入・テストは Basic 経路のみ**（login 専用ケースは追加しない）
- nginx 入口 Basic（#187）、MCP Cookie 化、失敗結果のキャッシュは対象外
- `SECURITY.md` に「Basic 成功キャッシュ（TTL・hash 一致で即無効化）」を 1 段落追記する（#170 と同様、契約の前提を文書化）

## 関連する知見

- L-085: 拒否系で compare を短絡しない（ダミー hash）
- L-095 / #170: login と basic の試行カウンタ分離
- L-1001: 入口 Basic とアプリ Basic の食い違い
- L-1028: RecordSuccess は当該 login+IP の失敗だけクリア
- L-213: セキュリティ前提は SECURITY.md に残す

## 検証（テスト）

- 同一 Basic 2 回: 2 回目は `checkPassword` 未呼び出し
- `TestVerifyCredentialsOutcomes`（または同等）: 初回成功 compare 1、同一資格の 2 回目 0。拒否系（missing / disabled / lookup 失敗 / wrong）は **成功キャッシュが温まっていても** compare 常に 1
- hash 差し替え後は再び compare
- Disabled 後は拒否（キャッシュがあっても受理しない）
- lookup 失敗（削除相当）後は拒否
- ロック中かつ同一 Basic でキャッシュ済みでも拒否（lookup/compare 0）
