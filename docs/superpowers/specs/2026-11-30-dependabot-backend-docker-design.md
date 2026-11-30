# Dependabot backend Dockerfile 設計

## 背景

#178 では Dependabot の docker を `deploy/` と `frontend/` のみにした。#215 で `backend/Dockerfile` も週次更新対象にする。

## 決めたこと

| 項目 | 決定 |
|--|--|
| 設定 | `.github/dependabot.yml` に `package-ecosystem: docker` / `directory: /backend` / `interval: weekly` |
| CI | docker ベース更新は Dependabot のみ（govulncheck 対象外。#178 と同じ） |

## 受け入れ

1. dependabot.yml に `/backend` の docker エントリがある
2. frontend / deploy と同型の週次スケジュール

## 検証

マージ後: GitHub → Insights → Dependency graph → Dependabot（または次回週次の docker PR）
