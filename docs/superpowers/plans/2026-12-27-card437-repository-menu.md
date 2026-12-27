# #437 リポジトリリンクの移動 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** プロジェクトを選ぶときにリポジトリを誤って開くことを防ぐ。

**Architecture:** 共通ヘッダーの App から選択中の URL を HeaderMenu に渡す。メニューは既存の URL 検証と閉じる処理を使い、ブラウザ標準のリンクを表示する。メニュー設定と API の保存形式を維持する。

**Tech Stack:** Angular、TypeScript、Vitest、Edge

**Spec:** [リポジトリリンクの移動](../specs/2026-12-27-card437-repository-menu-design.md)

## 1. 選択欄とメニューの回帰テスト

対象は `frontend/src/app/`。テストコマンドは `frontend/` で実行する。

- [ ] `project-switcher.spec.ts` で、URL があるプロジェクトを選んでも、選択欄と開いた候補にリンクがないことを確認する。表示設定は別の分岐なので、URL 設定済みで `openPanel(f)` を呼び、パネルが開いても選択欄全体にリンクがないことを確認する。続けて外部のボタンにフォーカスを移してパネルが閉じることを既存のテストで確かめる。
- [ ] `header-menu.component.spec.ts` の App を使うテストで、閉じている間の非表示、操作一覧の末尾、表示名、読み上げ名、前後の空白を除いた href、target、rel を確認する。クリックと Escape で閉じ、開閉ボタンにフォーカスが戻ること、設定のチェック欄に加わらないことも確認する（L-251）。
- [ ] 同じメニューを開いたまま ProjectSession の選択、保存値、切替中の状態、初期化状態を変える。別の URL に追従し、未設定・空白・HTTP・認証情報付き・選択なし・読込前・切替中には古い URL が残らないことを確認する（L-1493）。
- [ ] `npm test -- --watch=false --include=src/app/project-switcher.spec.ts --include=src/app/header-menu.component.spec.ts` を実行し、旧位置にリンクがあり新位置にないために失敗することを確かめる。

## 2. リンク表示を移す

- [ ] `project-switcher.html`、`project-switcher.ts`、`project-switcher.css` からリンク、URL の計算と専用スタイルを除く。検索、表示設定、エラー欄は残す。
- [ ] `app.html` の `app-header-menu` に `[repositoryUrl]="projectSession.bootstrapped() ? projectSession.activeProject()?.repositoryUrl : null"` を渡す。既存の `projectSwitching` と合わせて使う。
- [ ] `header-menu.component.ts` で `repositoryUrl = input<string | null | undefined>(null)` と `repositoryHref` を用意する。computed 内で切替中と文字列以外を除き、`isAllowedRepositoryUrl` が許可した URL を trim して返す。
- [ ] `header-menu.component.html` の区切り線の直前に、値がある場合だけ `li` と `a role="menuitem"` を出す。「リポジトリ」と読み上げ対象外の矢印を表示し、従来の aria-label、target、rel を移す。クリックで `close()` を呼び、標準の遷移を許す。既存の menuitem のスタイルを使い、必要な見た目の調整だけを `header-menu.component.css` に置く。
- [ ] 手順 1 のテストの成功後、`npm test -- --watch=false` と `npm run build` で全体を確認する。

## 3. 実ブラウザとコミット

- [ ] 320px 幅、横向きの 568×320、デスクトップで長いプロジェクト名、対象環境、検索、一覧とメニューの端を確認する。操作同士が重ならず、スクロールして最後の「メニュー設定」まで使えることを確かめる（L-671、L-8443、L-8338）。
- [ ] ローカル API で URL 設定済みと未設定を切り替える。リンクをクリックと Tab → Enter の両方で開き、別タブの URL、opener と参照元がないこと、元タブのフォーカス、Escape で遷移しないことを確かめる。外部への通信はテスト用の応答に置き換える。
- [ ] レビュー後に設計・計画を 1 コミット、選択欄からメニューへの移動と対応テストを 1 コミットに分ける。
