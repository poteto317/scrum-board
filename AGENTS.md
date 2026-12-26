# 開発の決まり

- GitHub Actions は、リポジトリの設定で無効にしている（#420）。有効に戻さない。PR にチェックは出ない。
- main に入れるコミットは、入れる前に `./scripts/security-checks.sh` で検査する（PR も、直接の push も）。落ちたら入れない。
  - 先に最新の main へ rebase する。検査の後に main が進んだら、もう一度 rebase して検査する。
  - Dependabot とほかの人の PR は、手元に取り出さない。main のスクリプトに、PR の先頭のコミットを渡す。取り出して実行すると、PR が書き換えたスクリプトが、手元の認証情報に届く場所で動く。
  - 使い方は [README](README.md) の「マージの前の検査」。
