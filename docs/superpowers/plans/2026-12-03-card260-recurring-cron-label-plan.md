# カード #260 繰り返し画面の cron 表記を日本語にする 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card260-recurring-cron-label-design.md`

**Goal:** 繰り返し画面のルール一覧で、よくある cron 式を日本語の表記（「毎週月曜 9:00」など）で出す。できない式は元の式のまま出す。元の式はツールチップで見られる。編集画面・API・データは変えない。

**Architecture:** 純粋関数 `describeCron(cron): string | null` を `cron-label.ts` に置く。`recurring.html` の一覧が `@let` で呼び、`null` なら元の式を出す。CSS は変えず、契約チェックに折り返しの指定を足す。

**気をつける知見（優先度 A・B から）:** L-044（認識できない入力を別の解釈へ黙って流さない → `null` で元の式）、L-046（数値は `^\d+$` で厳格に）、L-538（現在の日付を取り込まない）、L-1618（CSS の契約は `@media` の中を数えない。今回は `@media` を使わない既存の関数を使う）。

## 実施状況

Task 1〜4 は実施済み（コミットは Task 5 で未実施）。

- Task 1: `cron-label.spec.ts` を先に書き、モジュールが無い状態で赤を確認してから実装。
- Task 2: `recurring.spec.ts` の `cron label (#260)` を先に書き、日本語になる 2 件が赤になることを確認してから実装。
- Task 3: CSS 契約に `.recurring-main` の `display: flex`・`flex-wrap: wrap` を追加（`recurring.css` は変更なし）。
- ローカルレビュー第 1 周で追加: 日 29〜31 は「毎月」と読ませず変換しない、区切りは ASCII の空白だけ。先にテストを書いて 7 件が赤になることを確認してから実装。
- Task 4: `npm test`（契約チェック・CSS 契約の単体・ng テスト 1930 件）が緑、`npm run build` はエラー 0。狭い画面の実機の確認はできていない。

変異テスト（すべて赤になることを確認。合計 33 通り）:

- `describeCron` 21 通り: 分と時の取り違え、分の 0 埋め、曜日名の表、平日の判定、並び順、日と曜日の両方、月の除外、`?`、`Number()` への置換、フィールド数、空白の分割、境界（分 60、時 24、日 0・32、曜日 7）の 5 通り、範囲の逆順、継承プロパティ名、大文字小文字、3 要素の範囲、日曜の位置。
- 第 1 周の追加 4 通り: 日の上限を 31・27 にする、区切りを JS の `\s` に替える、空のフィールドの除去を外す。
- 組み込み 6 通り: `title` を常に付ける・付けない、元の式に戻す分岐を外す、表記を元の式に戻す、タイムゾーンの併記を外す、列名の併記を外す。
- CSS 契約 2 通り: `display: flex`・`flex-wrap: wrap` を外す。

## Task 1: `describeCron`（純粋関数）とそのテスト

**Files:** 新規 `frontend/src/app/cron-label.ts`、`frontend/src/app/cron-label.spec.ts`

- [ ] **先にテストを書く**（`cron-label.spec.ts`）。設計書「テスト」節の入力をすべて、期待値つきの表（`it.each`）にする。期待値の例:
  - `0 9 * * 1` → `毎週月曜 9:00`、`30 18 1 * *` → `毎月1日 18:30`、`0 9 * * *` → `毎日 9:00`、`0 0 * * *` → `毎日 0:00`、`59 23 * * *` → `毎日 23:59`、`05 09 * * *` → `毎日 9:05`
  - 曜日: `0 9 * * 0`・`SUN`・`sun` → `毎週日曜 9:00`、`0 9 * * 1,3,5` → `毎週月・水・金曜 9:00`、`0 9 * * 5,1` → `毎週月・金曜 9:00`、`0 9 * * 1,1` → `毎週月曜 9:00`、`0 9 * * 0,6` → `毎週土・日曜 9:00`（日曜は最後）、`0 9 * * 1-5`・`1,2,3,4,5`・`5,4,3,2,1`・`MON-FRI` → `平日 9:00`、`0 9 * * 1-FRI`・`MON,3,fri` → 集合に直した結果（`平日 9:00`・`毎週月・水・金曜 9:00`）、`0 9 * * 0-6` → `毎週月・火・水・木・金・土・日曜 9:00`、`0 9 * * 00` → `毎週日曜 9:00`、`0 9 01 * *` → `毎月1日 9:00`、`0 0 1 * *` → `毎月1日 0:00`、`0 0 28 * *` → `毎月28日 0:00`
  - 空白: ` 0 9 * * 1 `・`0  9 * * 1` → `毎週月曜 9:00`
  - `null`: `0 9 1 * 1`（日と曜日の両方）、`0 9 * 1 *`・`0 9 * JAN *`（月）、`*/5 * * * *`、`0,30 9 * * *`、`0 * * * *`、`0 9 1,15 * *`、`0 9 1-5 * *`、`0 9 */2 * *`、`0 9 * * 7`、`0 9 * * 1-5/2`、`0 9 * * FRI-MON`、`0 9 ? * *`、`0 9 * ? *`、`0 9 * * ?`、`@daily`、`CRON_TZ=Asia/Tokyo 0 9 * * 1`、`0 9 * *`、`0 9 * * 1 2`、空文字、`60 9 * * *`、`0 24 * * *`、`0 9 0 * *`、`0 9 29 * *`・`0 9 30 * *`・`0 0 31 * *`・`0 9 32 * *`、`\uFEFF0 9 * * 1`・`0 9\uFEFF* * 1`・`0\u30009 * * 1`・`0\u00A09 * * 1`、`1abc 9 * * *`、`1e1 9 * * *`、`0x9 9 * * *`、`+5 9 * * *`、`-1 9 * * *`、`0 9 * * 1,,3`、`0 9 * * 1-`、`0 9 * * constructor`
  - 呼び出すたびに結果が同じ（日付を取り込まない）: 同じ入力を 2 回呼んで等しいこと。
- [ ] `npx` ではなく `node scripts/run-ng-test.mjs --no-watch --include src/app/cron-label.spec.ts` で、ファイルが無いため赤になることを確認する。
- [ ] **実装する**（`cron-label.ts`）。設計書の規則どおり。文法を読み取る `parseSchedule`（`Schedule` 型を返す）と、文言を作る `formatSchedule` に分ける（SRP レビュー第 1 周で分割した最終形を下に載せる）。

```ts
const DOW_NAMES: Record<string, number> = {
  sun: 0,
  mon: 1,
  tue: 2,
  wed: 3,
  thu: 4,
  fri: 5,
  sat: 6,
};
const DOW_CHARS = ['日', '月', '火', '水', '木', '金', '土'];
const WEEKDAYS = [1, 2, 3, 4, 5];
/** 曜日の並び（月曜始まり、日曜は最後）。「毎週」の表記はこの順に曜日名を並べる。 */
const WEEK_ORDER_MON_FIRST = [1, 2, 3, 4, 5, 6, 0];
/**
 * フィールドの区切り。ASCII の空白だけ。JS の `\s` は BOM も空白にするので使わない。
 * 全角空白・ノーブレークスペースは、サーバーが空白として受け付けても変換せず、元の式を出す（安全な側に倒す）。
 */
const FIELD_SEPARATOR = /[ \t\n\v\f\r]+/;
/** 「毎月」の表記に変換する最大の日（28）。29〜31 日は、その日のない月に実行されないので変換しない。 */
const MAX_CONVERTED_MONTH_DAY = 28;

/** `^\d+$` に一致する文字列だけを 10 進数として読む。範囲の外・数字以外は null（Number() の緩い解釈に頼らない）。 */
function parseIntInRange(text: string, min: number, max: number): number | null {
  if (!/^\d+$/.test(text)) return null;
  const n = parseInt(text, 10);
  return n >= min && n <= max ? n : null;
}

/** 曜日 1 つ（数字 0〜6 か、SUN〜SAT。大文字・小文字は区別しない）。読めなければ null。 */
function parseDow(text: string): number | null {
  const name = text.toLowerCase();
  return Object.hasOwn(DOW_NAMES, name) ? DOW_NAMES[name] : parseIntInRange(text, 0, 6);
}

/** カンマで区切った曜日の 1 要素（数字・名前、または `始点-終点` の範囲）を曜日の一覧にする。読めなければ null。 */
function dowPart(part: string): number[] | null {
  const ends = part.split('-');
  if (ends.length === 1) {
    const day = parseDow(ends[0]);
    return day === null ? null : [day];
  }
  if (ends.length !== 2) return null;
  const from = parseDow(ends[0]);
  const to = parseDow(ends[1]);
  if (from === null || to === null || from > to) return null;
  return Array.from({ length: to - from + 1 }, (_, i) => from + i);
}

/** 曜日のフィールド（数字・名前・範囲・リストの混在）を曜日の集合に直す。読めなければ null。 */
function dowSet(field: string): Set<number> | null {
  const days = new Set<number>();
  for (const part of field.split(',')) {
    const parsed = dowPart(part);
    if (parsed === null) return null;
    for (const day of parsed) days.add(day);
  }
  return days;
}

/** 読み取った実行の予定。文法（どの形か）だけを持ち、文言は持たない。 */
type Schedule =
  | { kind: 'daily'; hour: number; minute: number }
  | { kind: 'weekly'; hour: number; minute: number; days: Set<number> }
  | { kind: 'monthly'; hour: number; minute: number; dayOfMonth: number };

/** 5 フィールドの cron 式を、変換できる形に読み取る。できなければ null（式の文字列だけで決まり、現在の日付は読まない）。 */
function parseSchedule(cron: string): Schedule | null {
  const fields = cron.split(FIELD_SEPARATOR).filter((field) => field !== '');
  if (fields.length !== 5) return null;
  const [minuteField, hourField, domField, monthField, dowField] = fields;
  const minute = parseIntInRange(minuteField, 0, 59);
  const hour = parseIntInRange(hourField, 0, 23);
  if (minute === null || hour === null || monthField !== '*') return null;
  if (domField === '*' && dowField === '*') return { kind: 'daily', hour, minute };
  if (domField === '*') {
    const days = dowSet(dowField);
    return days ? { kind: 'weekly', hour, minute, days } : null;
  }
  if (dowField === '*') {
    const dayOfMonth = parseIntInRange(domField, 1, MAX_CONVERTED_MONTH_DAY);
    return dayOfMonth === null ? null : { kind: 'monthly', hour, minute, dayOfMonth };
  }
  return null;
}

/** 月〜金のちょうど 5 日なら「平日」。それ以外は「毎週」＋月〜日の順（日曜は最後）の曜日名を「・」でつなぎ、末尾に「曜」。 */
function weekLabel(days: Set<number>): string {
  if (days.size === WEEKDAYS.length && WEEKDAYS.every((day) => days.has(day))) return '平日';
  const ordered = WEEK_ORDER_MON_FIRST.filter((day) => days.has(day));
  return `毎週${ordered.map((day) => DOW_CHARS[day]).join('・')}曜`;
}

/** 予定を日本語の表記にする（文言だけを持つ）。時は 0 埋めなし、分は 2 桁。 */
function formatSchedule(schedule: Schedule): string {
  const time = `${schedule.hour}:${String(schedule.minute).padStart(2, '0')}`;
  switch (schedule.kind) {
    case 'daily':
      return `毎日 ${time}`;
    case 'weekly':
      return `${weekLabel(schedule.days)} ${time}`;
    case 'monthly':
      return `毎月${schedule.dayOfMonth}日 ${time}`;
  }
}

/**
 * cron 式（5 フィールド）を日本語の表記にする。よくある形（毎日・毎週・毎月・平日）だけを変換し、
 * できなければ null を返す（呼び出し側が元の式をそのまま出す）。
 */
export function describeCron(cron: string): string | null {
  const schedule = parseSchedule(cron);
  return schedule ? formatSchedule(schedule) : null;
}
```

- [ ] 緑を確認する。
- [ ] 変異（設計書「変異テスト」の `describeCron` 側）を 1 つずつ入れて赤を確認し、戻す。

## Task 2: 一覧への組み込み

**Files:** `frontend/src/app/recurring.ts`、`frontend/src/app/recurring.html`、`frontend/src/app/recurring.spec.ts`

- [ ] **先にテストを書く**（`recurring.spec.ts` の `Recurring page` に追加）。一覧の `.recurring-meta` の `textContent` と、その中の `span[title]` だけを見る。
  - `rule({ id: 1, name: '週次', cron: '0 9 * * 1' })`（`rule()` の引数は `id` と `name` が必須）: `.recurring-meta` の `textContent` が空白を詰めて `毎週月曜 9:00 · Asia/Tokyo · Todo`（fixture のタイムゾーンと、`setup` の `board()` モックの列 1 = `Todo`）になり、`0 9 * * 1` の文字列は出ない。`span[title]` の `title` が `0 9 * * 1`。
  - `rule({ id: 2, name: '五分', cron: '*/5 * * * *' })`: `.recurring-meta` に `*/5 * * * *` がそのまま出て、`title` 属性を持つ `span` が無い。
  - 2 つのルールを並べても、それぞれの行で正しい（行ごとに独立）。
  - 編集ダイアログを開いたとき、cron の入力欄の値が元の式（`0 9 * * 1`）のまま（日本語にならない）。
  - 現状（元の式が出る）で、1 つ目と 3 つ目が赤になることを確認する。
- [ ] **実装する。** `recurring.ts` に `readonly cronLabel = describeCron;` を足し、`recurring.html` のルール一覧を次のようにする。

```html
@let cronText = cronLabel(rule.cron);
<span class="recurring-meta"
  ><span [attr.title]="cronText ? rule.cron : null">{{ cronText ?? rule.cron }}</span> ·
  {{ rule.timezone }} · {{ columnName(rule.columnId) }}</span
>
```

- [ ] 緑を確認する。変異（`title` を常に付ける・付けない、`null` のときに元の式を出す分岐を外す、タイムゾーン・列名の併記を外す）で赤になることを確認して戻す。

## Task 3: CSS の契約（折り返し）

**Files:** `frontend/scripts/check-dialog-modal-open-css.mjs`

- [ ] 既存の `recurring.css` の契約（#257 の `for` ループ）に `['.recurring-main', 'display', 'flex', '#260']`・`['.recurring-main', 'flex-wrap', 'wrap', '#260']` を足し、先頭のコメントにも #260 を書く。`recurring.css` は変えない。
- [ ] `recurring.css` の `.recurring-main` から `flex-wrap: wrap;` を一時的に外し、`npm run test:css-contract` が赤になることを確認して戻す（`display: flex` も同様）。

## Task 4: 検証

- [ ] 設計書「変異テスト」の全項目を実施し、結果をこの文書の「実施状況」に記録する。実装に対応する箇所が無い項目は、次のように具体的な変更にする。
  - 「`?` の除外を外す」: `?` を `*` と同じ扱いにする分岐を足し、`0 9 ? * *`・`0 9 * ? *`・`0 9 * * ?` のテストが赤になる。
  - 「日と曜日の両方が指定された式の除外を外す」: `parseSchedule` の最後の `return null` を、日の値を使った毎月の予定を返す処理に替え、`0 9 1 * 1` のテストが赤になる。
  - 「曜日の集合の並べ替え・重複除去を外す」: `weekLabel` を、集合ではなく入力の順に並べる実装に替え、`5,1`・`0,6` のテストが赤になる。
- [ ] `npm test`（契約チェック・CSS 契約の単体・ng テスト）と `npm run build` が通ることを確認する。
- [ ] 実機（狭い画面）は確認できていないこととして、PR と完了報告に書く。

## Task 5: コミット（`/commit-ja` で責務ごとに分ける）

① `feat: cron 式を日本語の表記にする describeCron を追加する（#260）`（`cron-label.ts` と spec）
② `feat: 繰り返し画面のルール一覧に cron の日本語の表記を出す（#260）`（`recurring.ts`・`.html`・`.spec.ts`）
③ `test: 繰り返し画面の一覧の折り返しの指定を CSS の契約に足す（#260）`（`check-dialog-modal-open-css.mjs`）
④ `docs: 繰り返し画面の cron 表記の設計書と実装プランを追加する（#260）`
