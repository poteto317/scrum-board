# カード #266 アーカイブと繰り返しをサイドバーへ移す 実装プラン

設計書: `docs/superpowers/specs/2026-12-03-card266-sidebar-archive-recurring-design.md`

**目的:** アーカイブ（`/archive`）と繰り返し（`/recurring`）の入口を、ハンバーガーメニューからサイドバーへ移す。サーバーは変えない。

**気をつける知見:** L-175（変異の前提を確かめる）、L-015（項目を外すときの保存処理の確認。未知の ID を捨てない）、L-1626（外して効くことを確かめる）、L-203（プランのコードと実際のファイルを合わせる）。変異のとき `git checkout` / `git restore` は使わず、`mktemp -d` へ退避して `cmp` で戻す。

**作業ディレクトリ:** `frontend/`（`export PATH=$HOME/.nvm/versions/node/v24.15.0/bin:$PATH`、テストは `node scripts/run-ng-test.mjs --no-watch --include <spec>`）。

## 変更ファイル

- 変更: `frontend/src/app/app.html`（サイドバーに 2 リンク）、`header-menu.ts`・`header-menu.component.ts`（項目の削除）、`README.md`（17 行目）
- テスト: `app.spec.ts`・`header-menu.spec.ts`・`header-menu-session.spec.ts`・`recurring.spec.ts`・`archive.spec.ts`

## Task 1: 失敗するテストを先に書く（赤）

- [x] `app.spec.ts` の「lists every nav link in the sidebar…」のリンク一覧の期待値の末尾に `{ href: '/archive', text: 'アーカイブ' }`、`{ href: '/recurring', text: '繰り返し' }` を足す。畳んだ状態の `aria-label` の一覧の末尾に `'アーカイブ'`、`'繰り返し'` を足す。
- [x] `app.spec.ts` の `describe('App header and sidebar')` に 2 件を足す（既存の `setup`・`openHeaderMenu`・`headerMenuItem` を使う）:

```ts
  it('no longer offers archive and recurring in the hamburger menu or its settings', () => {
    const { f } = setup();
    openHeaderMenu(f);
    expect(headerMenuItem(f, 'open_projects')).toBeTruthy(); // the menu did open
    expect(headerMenuItem(f, 'open_archive')).toBeNull();
    expect(headerMenuItem(f, 'open_recurring')).toBeNull();
    const text = (f.nativeElement.querySelector('.header-menu-popover') as HTMLElement).textContent ?? '';
    expect(text).not.toContain('アーカイブ');
    expect(text).not.toContain('繰り返し');
    const settings = [...f.nativeElement.querySelectorAll('.header-menu-popover [role="menuitem"]')].find(
      (b) => b.textContent?.trim() === 'メニュー設定',
    ) as HTMLButtonElement;
    settings.click();
    f.detectChanges();
    const labels = [...f.nativeElement.querySelectorAll('.header-menu-settings-list label')].map(
      (l) => l.textContent?.trim(),
    );
    expect(labels).toContain('プロジェクト'); // the settings list did open
    expect(labels).not.toContain('アーカイブ');
    expect(labels).not.toContain('繰り返し');
  });

  it('goes to archive and recurring from the sidebar and marks only that link as the current page', async () => {
    const { f } = setup({}, [
      { path: '', component: SpecStubPage },
      { path: 'archive', component: SpecStubPage },
      { path: 'recurring', component: SpecStubPage },
    ]);
    const router = TestBed.inject(Router);
    const current = () =>
      [...f.nativeElement.querySelectorAll('.app-nav a[aria-current="page"]')].map((a) =>
        a.getAttribute('href'),
      );
    for (const path of ['/archive', '/recurring']) {
      await router.navigateByUrl('/');
      f.detectChanges();
      expect(current()).toEqual(['/']);
      (f.nativeElement.querySelector(`.app-nav a[href="${path}"]`) as HTMLAnchorElement).click();
      await f.whenStable();
      f.detectChanges();
      expect(router.url).toBe(path);
      expect(current()).toEqual([path]);
      expect(f.nativeElement.querySelectorAll('.app-nav a.active').length).toBe(1);
    }
  });
```

- [x] `header-menu.spec.ts`: 「lists catalog ids per pageKind…」の board・itemDetail、「computes visible items…」の board・itemDetail の期待値から `'open_archive'`・`'open_recurring'` の行を除く。「empty workspace…」の `toHaveLength(8)` を `6`、`(11)` を `9` にする。次を足す:

```ts
  it('no longer lists archive and recurring as catalog items', () => {
    expect(isCatalogItemId('open_archive')).toBe(false);
    expect(isCatalogItemId('open_recurring')).toBe(false);
    expect(isCatalogItemId('open_projects')).toBe(true);
  });
```

  （`isCatalogItemId` を import に足す。）
- [x] `header-menu-session.spec.ts` に足す（`'debounces PUT with all three keys'` の次）:

```ts
  it('keeps hidden ids that are no longer in the catalog when saving again', async () => {
    vi.useFakeTimers();
    session.load();
    http.expectOne('/api/header-menu').flush({
      board: { hiddenIds: ['open_archive', 'open_recurring'] },
      backlog: { hiddenIds: [] },
      itemDetail: { hiddenIds: [] },
    });
    session.setHidden('board', 'open_projects', true);
    await vi.advanceTimersByTimeAsync(300);
    const req = http.expectOne('/api/header-menu');
    expect(req.request.body.board.hiddenIds).toEqual(['open_archive', 'open_recurring', 'open_projects']);
    req.flush(req.request.body);
  });
```

- [x] `archive.spec.ts` の `describe('Archive route')` に、`/archive` のルートが `authGuard`（`canActivate`）付きであることの件を足す（ローカルレビュー第 1 周で追加。`canActivate` の行を外す変異で赤）。
- [x] `recurring.spec.ts`: `describe('Header open_recurring')` の名前を `describe('Recurring page entry')` にし、`catalogLabel` の `it` を削除、残す 2 件はそのまま。`describe('App host open_recurring wiring (L-925)')` を丸ごと削除。import を整理する（`noUnused*` の設定が無く、ビルドの警告は出ないので、名前で直す）: `import { catalogLabel, resolvePageKind }` は `resolvePageKind` だけにする。`import { App } from './app'` は削除する。`import { provideRouter, Router }` は `provideRouter` だけにする（`provideRouter` は 140 行目付近で使われる）。`class SpecStubPage`（と `Component` の import）は削除する（削除する describe の中でしか使われていない）。`of`・`Subject`・`throwError`・`afterEach`・`vi`・`TestBed` は、ほかの箇所で使われているので残す。削除のあと、各名前が残りのファイルで本当に使われていないかを `grep` で確かめる。
- [x] `node scripts/run-ng-test.mjs --no-watch --include src/app/app.spec.ts`（ほか 3 ファイルも）で、サイドバー・ハンバーガー・カタログ・保存の件が赤になることを確認する（保存の保持の件は、今の実装でも緑のままでよい。回帰の固定が目的）。

## Task 2: 実装（緑）

- [x] `app.html`: ロードマップの `</a>` の次（`</nav>` の前）に、既存の書き方で次の 2 リンクを足す。

```html
        <a
          routerLink="/archive"
          routerLinkActive="active"
          ariaCurrentWhenActive="page"
          [attr.aria-label]="collapsed() ? 'アーカイブ' : null"
        >
          @if (collapsed()) {
            <svg
              class="nav-icon nav-icon-archive"
              aria-hidden="true"
              width="16"
              height="16"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <rect x="3" y="4" width="18" height="4" rx="1" />
              <path d="M5 8v11h14V8" />
              <path d="M10 12h4" />
            </svg>
          } @else {
            <span class="nav-label">アーカイブ</span>
          }
        </a>
        <a
          routerLink="/recurring"
          routerLinkActive="active"
          ariaCurrentWhenActive="page"
          [attr.aria-label]="collapsed() ? '繰り返し' : null"
        >
          @if (collapsed()) {
            <svg
              class="nav-icon nav-icon-recurring"
              aria-hidden="true"
              width="16"
              height="16"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M4 12a8 8 0 0 1 14-5.3L20 9" />
              <path d="M20 4v5h-5" />
              <path d="M20 12a8 8 0 0 1-14 5.3L4 15" />
              <path d="M4 20v-5h5" />
            </svg>
          } @else {
            <span class="nav-label">繰り返し</span>
          }
        </a>
```

- [x] `header-menu.ts`: `HeaderMenuItemId` から `'open_archive'`・`'open_recurring'` を、`HEADER_MENU_CATALOG` から対応する 2 行を除く。`resolvePageKind` は変えない。
- [x] `header-menu.component.ts`: `onActionClick` の `case 'open_archive'`・`case 'open_recurring'` の 2 ブロックと、`actionDisabled` の条件の 2 行を除く。
- [x] `README.md` 17 行目の「ヘッダーの「アーカイブ」から参照」を「サイドバーの「アーカイブ」から参照」に直す。繰り返しの記述（`README.md` を `grep -n "繰り返し\|ヘッダー\|ハンバーガー"`）に「ヘッダー／メニュー」の入口の記述があれば同様に直す。
- [x] Task 1 のテストが緑になる。`npm test`（全体）と `npm run build` を通す。

## Task 3: 変異テスト

変異の前に、元のファイルでテストが緑であることを確かめる。変異のあとは `diff` で変異が実際に入ったことを確かめ、落ちたテストの失敗メッセージが狙いの行（リンク一覧・`aria-label`・`aria-current` など）であることを確かめる（リンクを消す変異は `querySelector` が null になる TypeError でも赤くなるが、それは「現在のページ」を検知した証拠にならないので、メッセージを見て判断する）。対象ファイルを `mktemp -d` のディレクトリへ退避し、1 つずつ変異を入れて指定のテストが赤になることを確かめ、毎回退避から戻して `cmp` で一致を確かめる（`git checkout` は使わない）。

| 変異 | 赤になるテスト |
| --- | --- |
| サイドバーの「アーカイブ」のリンクを消す | `app.spec` のリンク一覧・畳んだ状態の `aria-label`・現在のページ |
| 「繰り返し」のリンクを消す | 同上 |
| 2 つの `routerLink` を取り違える | リンク一覧・現在のページ |
| `[attr.aria-label]` を外す（どちらか） | 畳んだ状態の `aria-label` |
| `routerLinkActive` を外す | 現在のページ |
| `ariaCurrentWhenActive` を外す | 現在のページ |
| `HeaderMenuItemId` のユニオンと `HEADER_MENU_CATALOG` の両方に `open_archive` を戻す（ユニオンだけ・カタログだけだと型エラーでテスト全体がビルドに落ちるので、両方戻す。`onActionClick` の `case` と `actionDisabled` は戻さない） | `header-menu.spec`（一覧・数・`isCatalogItemId`）・`app.spec`（ハンバーガーに項目が出る） |
| 同じく `open_recurring` を戻す | 同上 |
| `setHidden` で保存前にカタログに無い ID を捨てる | `header-menu-session.spec`（保持） |
| `cloneHeaderMenuPagePrefs`（読み込み側）で `isCatalogItemId` により絞る | `header-menu-session.spec`（保持） |

## Task 4: 検証

- [x] リポジトリのルートで `git status`・`git diff --stat`。`grep -rn "open_archive\|open_recurring" frontend/src` が、`header-menu*.spec.ts`・`app.spec.ts` のテスト内の文字列だけになっていること。`backend` は変更なし。
- [x] 実機（画面幅の狭い端末・実際のサイドバー）の目視は未実施であること、サーバーの許可リストと保存済みの `hiddenIds` の掃除は別カードであることを、PR に書く。
- [x] 実行したコマンドと結果を「実施状況」に書くまで、この Task を完了にしない。

## 実施状況

- Task 1（赤）: `app.spec`（リンク一覧・畳んだ状態の `aria-label`・ハンバーガーに無い・クリックで遷移して現在のページ）、`header-menu.spec`（一覧・数・`isCatalogItemId`）、`header-menu-session.spec`（保存済みの ID を保持）、`recurring.spec`（入口の整理）を先に直し、`app.spec` と `header-menu.spec` の 8 件が赤になることを確認した（保持の件は、今の実装でも緑。回帰の固定が目的）。
- Task 2（緑）: `app.html` に 2 リンク、`header-menu.ts`・`header-menu.component.ts` から 2 項目、`README.md` 17 行目。`npm test`（157 ファイル・1952 件）と `npm run build` が成功。`recurring.spec.ts` の import は、`Component`・`Router`・`App`・`catalogLabel`・`SpecStubPage` を削除。
- Task 3（変異テスト）: 退避は `mktemp -d`、毎回 `cmp` で復元を確認。どれも変異が入り、赤になった。
  - アーカイブ／繰り返しのリンクを消す → 赤（リンク一覧・現在のページ・畳んだ状態）
  - `routerLink` を取り違える → 赤（リンク一覧）
  - `aria-label` を外す（2 つ）→ 赤（畳んだ状態）
  - `routerLinkActive` を外す・`ariaCurrentWhenActive` を外す → 赤（現在のページ）
  - ユニオンとカタログに `open_archive`／`open_recurring` を戻す → 赤（一覧・数・ハンバーガー）
  - `cloneHeaderMenuPagePrefs` で `isCatalogItemId` により絞る → 赤（保持）
  - `setHidden` で保存前にカタログに無い ID を捨てる → 赤（保持）。最初の変異は初期値だけを直す弱いもので緑だったので、実際に捨てる箇所（`[...cur.hiddenIds, itemId]`）に直して赤を確認した
- Task 4（検証・未確認）: `grep` の `open_archive`・`open_recurring` は、テスト内の文字列だけ。`backend` は変更なし。実機（狭い画面・実際のサイドバー）の目視は未実施。サーバーの許可リストと保存済みの `hiddenIds` の掃除は別カード。

## Task 5: コミット（`/commit-ja`）

1. `feat: アーカイブと繰り返しの入口を、ハンバーガーメニューからサイドバーへ移す（#266）`（`app.html`・`header-menu.ts`・`header-menu.component.ts`・各 spec・`README.md`）
2. `docs: アーカイブと繰り返しのサイドバー移動の設計書と実装プランを追加する（#266）`
