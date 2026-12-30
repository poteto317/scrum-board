import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { EMPTY, of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { UserPublic } from './auth';
import { ProjectInvitations } from './project-invitations';
import { ProjectPlatforms } from './project-platforms';
import { Project } from './models';
import { ProjectSession } from './project-session';
import { ProjectsPage } from './projects';
import { componentCss } from './test/component-css';
import { stubDialog } from './test/dialog-stub';

const projects = [
  { id: 1, name: 'メイン', position: 0, repositoryUrl: null as string | null, canManage: true },
  { id: 2, name: '次', position: 1, repositoryUrl: null as string | null, canManage: true },
];

describe('ProjectsPage', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(extra: Record<string, unknown> = {}, user: UserPublic | null = null) {
    const api = {
      listProjects: vi.fn(() => of({ projects })),
      listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
      listProjectInvitations: vi.fn(() => of({ invitations: [] })),
      board: vi.fn(() =>
        of({
          columns: [],
          items: [],
          settings: { cardLayout: 'pack', activeProjectId: 1 },
        }),
      ),
      patchBoardSettings: vi.fn((body: { activeProjectId: number }) =>
        of({ settings: { cardLayout: 'pack', activeProjectId: body.activeProjectId } }),
      ),
      createProject: vi.fn(() => of({ id: 3, name: '新規', position: 2 })),
      patchProject: vi.fn(() => of({ id: 1, name: '改名', position: 0 })),
      deleteProject: vi.fn(() => of(undefined)),
      reorderProjects: vi.fn((projectIds: number[]) =>
        of({
          projects: projectIds.map((id, position) => {
            const p = [...projects, { id: 3, name: '新規', position: 2 }].find((x) => x.id === id)!;
            return { ...p, position };
          }),
        }),
      ),
      ...extra,
    };
    TestBed.configureTestingModule({
      imports: [ProjectsPage],
      providers: [provideRouter([]), { provide: Api, useValue: api }],
    });
    TestBed.inject(AuthSession).user.set(user);
    const session = TestBed.inject(ProjectSession);
    session.projects.set(projects.map((p) => ({ ...p })));
    session.activeId.set(1);
    session.bootstrapped.set(true);
    TestBed.inject(ProjectInvitations); // App uses it before any page is open
    TestBed.tick();
    const f = TestBed.createComponent(ProjectsPage);
    f.detectChanges();
    return { f, api, session };
  }

  function withDialogPolyfill(f: ReturnType<typeof setup>['f'], run: () => void) {
    const restoreDialog = stubDialog();
    try {
      run();
    } finally {
      f.componentInstance.saving.set(false);
      f.componentInstance.modalOpen.set(false);
      f.detectChanges();
      restoreDialog();
    }
  }

  const received = {
    id: 5,
    projectName: '招待先',
    invitedBy: { loginName: 'taro', displayName: '太郎' },
    expiresAt: '2027-01-07T03:00:00Z',
  };

  it('links each project to its tech page and leaves the active project alone', () => {
    const { f, api, session } = setup();
    const links = [
      ...f.nativeElement.querySelectorAll('.project-actions a'),
    ] as HTMLAnchorElement[];
    expect(links.map((a) => [a.getAttribute('href'), a.getAttribute('aria-label')])).toEqual([
      ['/projects/1/tech', 'メイン の技術情報'],
      ['/projects/2/tech', '次 の技術情報'],
    ]);
    const go = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    links[1].click();
    expect(go).toHaveBeenCalledOnce();
    expect(session.activeId()).toBe(1);
    expect(api.patchBoardSettings).not.toHaveBeenCalled();
  });

  it('explains who may edit platforms, delete a project and manage invitations', () => {
    const { f } = setup();
    expect(f.nativeElement.querySelector('.page-heading').textContent).toContain(
      '対象環境の設定、プロジェクトの削除、参加者の招待・削除は作成者と管理者だけができます。',
    );
  });

  it('reads the invitations when it opens, and moves the focus to its heading after the last', async () => {
    const listReceivedInvitations = vi
      .fn()
      .mockReturnValueOnce(of({ invitations: [received] }))
      .mockReturnValue(of({ invitations: [] }));
    const { f } = setup({
      listReceivedInvitations,
      acceptInvitation: vi.fn(() => of({ projectId: 9 })),
    });
    document.body.append(f.nativeElement);
    try {
      expect(listReceivedInvitations).toHaveBeenCalledTimes(1);
      f.nativeElement.querySelector('[aria-label="「招待先」に参加する"]').click();
      f.detectChanges();
      await f.whenStable();
      expect(document.activeElement).toBe(f.nativeElement.querySelector('h1'));
      expect(f.nativeElement.textContent).toContain('「招待先」に参加しました。');
    } finally {
      f.nativeElement.remove();
    }
  });

  it('does not ask for invitations during a trial', () => {
    const listReceivedInvitations = vi.fn(() => of({ invitations: [] }));
    const user = { id: 1, trialEndsAt: '2026-12-26T05:05:00Z' } as UserPublic;
    setup({ listReceivedInvitations }, user);
    expect(listReceivedInvitations).not.toHaveBeenCalled();
  });

  describe('対象環境（#443）', () => {
    let restoreDialog: () => void;
    beforeEach(() => {
      restoreDialog = stubDialog();
    });
    afterEach(() => {
      TestBed.resetTestingModule(); // ダイアログの close() は、スタブを戻す前に呼ばれる
      restoreDialog();
    });

    type Page = ReturnType<typeof setup>['f'];
    const host = (f: Page) => f.nativeElement as HTMLElement;
    const opener = (f: Page, name = 'メイン') =>
      host(f).querySelector<HTMLButtonElement>(`button[aria-label="${name} の対象環境を設定"]`);
    const editor = (f: Page) => host(f).querySelector<HTMLElement>('app-project-platforms');
    const box = (f: Page, value: string) =>
      editor(f)!.querySelector<HTMLInputElement>(`input[value="${value}"]`)!;
    const saveButton = (f: Page) =>
      editor(f)!.querySelector<HTMLButtonElement>('.form-actions button')!;
    const closeButton = (f: Page) =>
      editor(f)!.querySelector<HTMLButtonElement>('button[aria-label="閉じる"]')!;
    const press = (f: Page, el: HTMLElement) => {
      el.click();
      f.detectChanges();
    };
    const dialogEvent = (f: Page, type: 'cancel' | 'close') => {
      const event = new Event(type, { cancelable: true });
      editor(f)!.querySelector('dialog')!.dispatchEvent(event);
      f.detectChanges();
      return event;
    };
    const labels = (f: Page) =>
      [...host(f).querySelectorAll('ul.project-platform-labels')].map((ul) => [
        ul.getAttribute('aria-label'),
        [...ul.querySelectorAll('li')].map((li) => li.textContent!.trim()),
      ]);
    const checked = (f: Page) =>
      [...editor(f)!.querySelectorAll<HTMLInputElement>('input:checked')].map((i) => i.value);
    const alerts = (f: Page) =>
      [...host(f).querySelectorAll('[role="alert"]')].map((e) => e.textContent!.trim());

    function platforms(extra: Record<string, unknown> = {}, saved: Project['platforms'] = ['iOS']) {
      const context = setup(extra);
      context.session.projects.set([{ ...projects[0], platforms: saved }, { ...projects[1] }]);
      context.f.detectChanges();
      return context;
    }
    const echo = () =>
      vi.fn((_id: number, changes: Partial<Project>) => of({ ...projects[0], ...changes }));

    it('一覧は対象環境をラベルで出し、設定のボタンは管理できる行だけに出す', () => {
      const { f, session } = setup();
      session.projects.set([
        { ...projects[0], platforms: [] },
        { ...projects[1], canManage: false, platforms: ['Windows', 'Web'] },
      ]);
      f.detectChanges();
      expect(labels(f)).toEqual([['次 の対象環境', ['Windows', 'Web']]]);
      expect(host(f).querySelectorAll('input[type="checkbox"]')).toHaveLength(0);
      expect(opener(f)).not.toBeNull();
      expect(opener(f, '次')).toBeNull();
    });

    it('ダイアログで選んで保存すると閉じて、ラベルと通知が変わる', () => {
      const patch = echo();
      const { f } = platforms({ patchProject: patch }, ['iOS', 'Mac']);
      press(f, opener(f)!);
      expect(editor(f)!.querySelector('h2')?.textContent).toContain('対象環境');
      expect(editor(f)!.textContent).toContain('メイン');
      expect([...editor(f)!.querySelectorAll('input')].map((i) => i.value)).toEqual([
        'Web', 'Android', 'iOS', 'iPadOS', 'Windows', 'Mac', 'Linux',
      ]);
      expect(checked(f)).toEqual(['iOS', 'Mac']);
      press(f, box(f, 'Linux'));
      press(f, box(f, 'iPadOS'));
      press(f, saveButton(f));
      expect(patch).toHaveBeenCalledWith(1, { platforms: ['iOS', 'iPadOS', 'Mac', 'Linux'] });
      expect(editor(f)).toBeNull();
      expect(labels(f)).toEqual([['メイン の対象環境', ['iOS', 'iPadOS', 'Mac', 'Linux']]]);
      expect(host(f).textContent).toContain('「メイン」の対象環境を保存しました。');
    });

    it('長いプロジェクト名は、ダイアログの中で折り返す', () => {
      const { f } = platforms();
      press(f, opener(f)!);
      const name = editor(f)!.querySelector('#modal-platforms-project')!;
      expect(componentCss(name)('#modal-platforms-project', 'overflow-wrap')).toBe('anywhere');
    });

    it('保存値と同じ選択では、何も送らずに閉じる', () => {
      const patch = echo();
      const { f } = platforms({ patchProject: patch }, ['Mac', 'iOS']);
      press(f, opener(f)!);
      press(f, saveButton(f));
      expect(editor(f)).toBeNull();
      press(f, opener(f)!);
      press(f, box(f, 'Web'));
      press(f, box(f, 'Web'));
      press(f, saveButton(f));
      expect(editor(f)).toBeNull();
      expect(patch).not.toHaveBeenCalled();
    });

    it('× と cancel で閉じると、選択を捨てる', () => {
      const { f } = platforms();
      press(f, opener(f)!);
      press(f, box(f, 'Web'));
      press(f, closeButton(f));
      expect(editor(f)).toBeNull();
      press(f, opener(f)!);
      expect(checked(f)).toEqual(['iOS']);
      press(f, box(f, 'Web'));
      dialogEvent(f, 'cancel');
      expect(editor(f)).toBeNull();
    });

    it('保存の途中は閉じず、二重に送らない。失敗は中に出し、もう一度保存できる', () => {
      const pending = new Subject<never>();
      const patch = vi.fn().mockReturnValueOnce(pending)
        .mockReturnValueOnce(of({ ...projects[0], platforms: [] }));
      const { f, session } = platforms({ patchProject: patch });
      press(f, opener(f)!);
      press(f, box(f, 'iOS'));
      press(f, saveButton(f));
      press(f, saveButton(f));
      expect(patch).toHaveBeenCalledTimes(1);
      expect(patch).toHaveBeenCalledWith(1, { platforms: [] });
      expect(saveButton(f).getAttribute('aria-disabled')).toBe('true');
      expect(saveButton(f).disabled).toBe(false);
      expect(closeButton(f).disabled).toBe(true);
      expect(box(f, 'Web').matches(':disabled')).toBe(true);
      // ブラウザー既定の「閉じる」も止める
      expect(dialogEvent(f, 'cancel').defaultPrevented).toBe(true);
      expect(editor(f)).not.toBeNull();
      pending.error({ error: { message: '更新できません' } });
      f.detectChanges();
      expect(alerts(f)).toEqual(['更新できません']);
      expect(editor(f)!.querySelector('[role="alert"]')).not.toBeNull();
      expect(checked(f)).toEqual([]);
      press(f, saveButton(f));
      expect(editor(f)).toBeNull();
      expect(session.projects()[0].platforms).toEqual([]);
    });

    it('失敗の表示は、閉じるときと開くときに消える', () => {
      const { f, session } = platforms({
        patchProject: () => throwError(() => ({ error: { message: '更新できません' } })),
      });
      session.error.set('前の失敗');
      f.detectChanges();
      press(f, opener(f)!);
      expect(alerts(f)).toEqual([]);
      press(f, box(f, 'Web'));
      press(f, saveButton(f));
      expect(alerts(f)).toEqual(['更新できません']);
      press(f, closeButton(f));
      expect(alerts(f)).toEqual([]);
    });

    it('ほかの処理中は保存せず、× では閉じられる', () => {
      const patch = echo();
      const { f, session } = platforms({ patchProject: patch });
      press(f, opener(f)!);
      press(f, box(f, 'Web'));
      session.mutating.set(true);
      f.detectChanges();
      expect(box(f, 'Web').matches(':disabled')).toBe(true);
      press(f, saveButton(f));
      expect(patch).not.toHaveBeenCalled();
      expect(editor(f)).not.toBeNull();
      press(f, closeButton(f));
      expect(editor(f)).toBeNull();
    });

    it('close イベントや、管理できなくなったときに、ダイアログを消す', () => {
      const { f, session } = platforms();
      press(f, opener(f)!);
      dialogEvent(f, 'close');
      expect(editor(f)).toBeNull();
      press(f, opener(f)!);
      session.projects.set([{ ...projects[0], canManage: false }, projects[1]]);
      f.detectChanges();
      expect(editor(f)).toBeNull();
    });

    it('閉じられた後に保存が終わると、成功は通知せず反映し、失敗は画面に出す', () => {
      const first = new Subject<Project>();
      const second = new Subject<Project>();
      const patch = vi.fn().mockReturnValueOnce(first).mockReturnValueOnce(second);
      const { f } = platforms({ patchProject: patch });
      const saveThenClose = () => {
        press(f, opener(f)!);
        press(f, box(f, 'Web'));
        press(f, saveButton(f));
        dialogEvent(f, 'close');
        expect(editor(f)).toBeNull();
      };
      saveThenClose();
      // disabled にすると、閉じた後のフォーカスを戻せない
      expect(opener(f)!.disabled).toBe(false);
      expect(opener(f)!.getAttribute('aria-disabled')).toBe('true');
      press(f, opener(f)!);
      expect(editor(f)).toBeNull();
      first.next({ ...projects[0], platforms: ['Web', 'iOS'] });
      first.complete();
      f.detectChanges();
      expect(labels(f)).toEqual([['メイン の対象環境', ['Web', 'iOS']]]);
      expect(host(f).textContent).not.toContain('の対象環境を保存しました');
      saveThenClose();
      second.error({ error: { message: '更新できません' } });
      f.detectChanges();
      expect(alerts(f)).toEqual(['更新できません']);
    });

    it('閉じた後は、開いたボタンにフォーカスを戻す', async () => {
      const { f } = platforms({ patchProject: echo() });
      document.body.append(host(f));
      try {
        for (const leave of [closeButton, saveButton]) {
          opener(f)!.focus();
          press(f, opener(f)!);
          press(f, box(f, 'Web'));
          leave(f).focus(); // 実ブラウザでは、フォーカスはダイアログの中にある
          press(f, leave(f));
          await f.whenStable();
          expect(document.activeElement).toBe(opener(f));
          opener(f)!.blur();
        }
      } finally {
        host(f).remove();
      }
    });

    it('一覧から消えたら、ダイアログを消す', () => {
      const { f, session } = platforms();
      press(f, opener(f)!);
      session.projects.set([projects[1]]);
      f.detectChanges();
      expect(editor(f)).toBeNull();
      // 一覧に戻っても、操作していないのに開き直さない
      session.projects.set([...projects]);
      f.detectChanges();
      expect(editor(f)).toBeNull();
    });

    it('画面を離れた後に保存が終わっても、通知せずに値を反映する', () => {
      const pending = new Subject<Project>();
      const { f, session } = platforms({ patchProject: () => pending });
      press(f, opener(f)!);
      press(f, box(f, 'Web'));
      press(f, saveButton(f));
      const child = f.debugElement.query(By.directive(ProjectPlatforms))
        .componentInstance as ProjectPlatforms;
      const notice = vi.spyOn(child.notice, 'emit');
      f.destroy();
      pending.next({ ...projects[0], platforms: ['Web', 'iOS'] });
      pending.complete();
      expect(notice).not.toHaveBeenCalled();
      expect(session.projects()[0].platforms).toEqual(['Web', 'iOS']);
      expect(session.mutating()).toBe(false);
    });

    it('ダブルクリックの 2 回目は、ダイアログの中で何も動かさない', () => {
      const patch = echo();
      const { f } = platforms({ patchProject: patch });
      press(f, opener(f)!);
      const twice = (el: HTMLElement) => {
        el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 2 }));
        f.detectChanges();
      };
      twice(box(f, 'Web'));
      expect(checked(f)).toEqual(['iOS']);
      twice(closeButton(f));
      twice(saveButton(f));
      expect(editor(f)).not.toBeNull();
      expect(patch).not.toHaveBeenCalled();
    });

    it('押し続けたキーの繰り返しは、ボタンに届かない', () => {
      const { f } = platforms();
      const repeated = (el: HTMLElement) => {
        const event = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, cancelable: true });
        el.dispatchEvent(event);
        return event.defaultPrevented;
      };
      expect(repeated(opener(f)!)).toBe(true);
      press(f, opener(f)!);
      expect(repeated(closeButton(f))).toBe(true);
      expect(repeated(saveButton(f))).toBe(true);
    });
  });

  it('disables delete when only one project remains', () => {
    const { f, session } = setup();
    session.projects.set([projects[0]]);
    f.detectChanges();
    const del = [...f.nativeElement.querySelectorAll('button')].find(
      (b) => b.textContent?.trim() === '削除',
    ) as HTMLButtonElement;
    expect(del.disabled).toBe(true);
  });

  describe('プロジェクトの削除', () => {
    let restore: () => void;
    beforeEach(() => { restore = stubDialog(); });
    afterEach(() => restore());

    function deletion(extra = {}) {
      const { f, session, api } = setup(extra);
      const root: HTMLElement = f.nativeElement;
      const opener = () => root.querySelector<HTMLButtonElement>('.page-heading button + button');
      const select = () => root.querySelector<HTMLSelectElement>('dialog select')!;
      const remove = () => root.querySelector<HTMLButtonElement>('dialog .danger-button')!;
      function click(button: HTMLButtonElement) {
        button.click();
        f.detectChanges();
      }
      function choose(id: number) {
        select().value = String(id);
        select().dispatchEvent(new Event('change'));
        f.detectChanges();
      }
      return { f, session, api, root, opener, select, remove, click, choose };
    }

    it('追加の隣だけに表示し、管理できるものだけを候補にする', () => {
      const { f, session, root, opener, click, select, remove } = deletion();
      session.projects.set([projects[0], { ...projects[1], canManage: false }]);
      f.detectChanges();
      expect(root.querySelector('.projects-list')!.textContent).not.toContain('削除');
      expect(opener()!.previousElementSibling!.textContent!.trim()).toBe('追加');
      expect(opener()!.textContent!.trim()).toBe('削除');
      click(opener()!);
      expect([...select().options].map(o => o.value)).toEqual(['', '1']);
      expect(remove().disabled).toBe(true);
      session.projects.set(projects.map(p => ({ ...p, canManage: false })));
      f.detectChanges();
      expect(opener()).toBeNull();
      expect(select()).toBeNull();
      expect(document.activeElement).toBe(root.querySelector('h1'));
    });

    it('確認を断ると戻り、確定した対象だけを削除する', () => {
      const { session, api, opener, click, choose, select, remove, root } = deletion();
      const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValue(true);
      click(opener()!);
      choose(2);
      expect(confirm).not.toHaveBeenCalled();
      const repeat = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, cancelable: true });
      expect(remove().dispatchEvent(repeat)).toBe(false);
      click(remove());
      expect(confirm.mock.calls[0][0]).toContain('「ID 2：次」');
      expect(api.deleteProject).not.toHaveBeenCalled();
      expect(select().value).toBe('2');
      click(remove());
      expect(api.deleteProject).toHaveBeenCalledExactlyOnceWith(2);
      expect(session.activeId()).toBe(1);
      expect(select()).toBeNull();
      expect(document.activeElement).toBe(root.querySelector('h1'));
    });

    it('キャンセルとEscで選択を破棄し、元のボタンに戻る', () => {
      const { f, api, opener, click, choose, select, root } = deletion();
      click(opener()!);
      choose(1);
      click(root.querySelector<HTMLButtonElement>('dialog .secondary')!);
      expect(document.activeElement).toBe(opener());
      click(opener()!);
      expect(select().value).toBe('');
      choose(2);
      root.querySelector('dialog')!.dispatchEvent(new Event('cancel', { cancelable: true }));
      f.detectChanges();
      expect(document.activeElement).toBe(opener());
      expect(api.deleteProject).not.toHaveBeenCalled();
    });

    it('更新中は実行できず、権限や対象が失われたら選択を復活させない', () => {
      const { f, api, session, opener, click, choose, select, remove } = deletion();
      click(opener()!);
      choose(2);
      session.switching.set(true);
      f.detectChanges();
      expect(remove().disabled).toBe(true);
      session.switching.set(false);
      for (const list of [[projects[0], { ...projects[1], canManage: false }], [projects[0]]]) {
        session.projects.set(list);
        f.detectChanges();
        session.projects.set(projects);
        f.detectChanges();
        expect(select().value).toBe('');
        expect(remove().disabled).toBe(true);
        choose(2);
      }
      expect(api.deleteProject).not.toHaveBeenCalled();
      click(select().closest('dialog')!.querySelector<HTMLButtonElement>('.secondary')!);
    });

    it('同名の候補は選択と確認の両方でIDを示す', () => {
      const { f, session, opener, click, choose, select, remove } = deletion();
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      session.projects.set([
        ...projects.map(p => ({ ...p, name: '同名' })),
        { ...projects[1], id: 3, name: 'ID 1：同名' },
      ]);
      f.detectChanges();
      click(opener()!);
      expect([...select().options].slice(1).map(o => o.text)).toEqual([
        'ID 1：同名', 'ID 2：同名', 'ID 3：ID 1：同名',
      ]);
      choose(2);
      click(remove());
      expect(confirm.mock.calls[0][0]).toContain('ID 2：同名');
    });

    it('409ではダイアログを閉じてエラーを表示し、一覧を保持する', () => {
      const { session, root, opener, click, choose, remove } = deletion({
        deleteProject: () => throwError(() => ({
          status: 409, error: { message: 'アイテムがあるため削除できません' },
        })),
      });
      const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
      click(opener()!);
      choose(1);
      click(remove());
      expect(confirm.mock.calls[0][0]).toContain('このプロジェクトのラベルとステータスも消えます。');
      expect(session.projects()).toHaveLength(2);
      expect(root.querySelector('dialog')).toBeNull();
      expect(root.querySelector('[role=alert]')!.textContent).toContain('削除できません');
    });
  });

  it('shows the members of one project at a time', () => {
    const listProjectMembers = vi.fn((id: number) =>
      of({ members: [{ id, loginName: `u${id}`, displayName: `U${id}`, isCreator: true }] }),
    );
    const { f } = setup({ listProjectMembers });
    const buttons = [
      ...f.nativeElement.querySelectorAll('[aria-label$="の参加者"]'),
    ] as HTMLButtonElement[];
    const shown = () => {
      f.detectChanges();
      return [...f.nativeElement.querySelectorAll('app-project-members .name')].map((e) =>
        e.textContent.trim(),
      );
    };
    buttons[0].click();
    expect(shown()).toEqual(['U1（u1）']);
    expect(buttons[0].getAttribute('aria-expanded')).toBe('true');
    buttons[1].click();
    expect(shown()).toEqual(['U2（u2）']);
    buttons[1].click();
    expect(shown()).toEqual([]);
  });

  it('says that the user left, although the row is gone, and moves the focus to the heading', () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    let list = projects;
    const { f } = setup({
      listProjects: () => of({ projects: list }),
      listProjectMembers: () =>
        of({ members: [{ id: 9, loginName: 'me', displayName: '私', isCreator: false }] }),
      removeProjectMember: () => {
        list = [projects[0]];
        return of(undefined);
      },
    });
    TestBed.inject(AuthSession).user.set({
      id: 9,
      loginName: 'me',
      displayName: '私',
      role: 'member',
      disabled: false,
    });
    const el = f.nativeElement as HTMLElement;
    el.querySelectorAll<HTMLButtonElement>('[aria-label$="の参加者"]')[1].click();
    f.detectChanges();
    el.querySelector<HTMLButtonElement>('app-project-members li button')!.click();
    f.detectChanges();
    expect(el.querySelectorAll('.project-row')).toHaveLength(1);
    expect(el.querySelector('[role="status"]')?.textContent?.trim()).toBe('「次」から抜けました。');
    expect(document.activeElement).toBe(el.querySelector('h1'));
    el.querySelector<HTMLButtonElement>('[aria-label$="の参加者"]')!.click();
    f.detectChanges();
    expect(el.querySelector('[role="status"]')?.textContent?.trim()).toBe('');
  });

  it('creates then switches to the new project and closes the dialog', () => {
    const { f, api, session } = setup();
    withDialogPolyfill(f, () => {
      f.componentInstance.openAdd();
      f.detectChanges();
      f.componentInstance.projectForm.controls.name.setValue('新規');
      f.detectChanges();
      (f.nativeElement.querySelector('dialog form') as HTMLFormElement).dispatchEvent(
        new Event('submit'),
      );
      f.detectChanges();
      expect(api.createProject).toHaveBeenCalledWith('新規');
      expect(api.patchBoardSettings).toHaveBeenCalledWith({ activeProjectId: 3 });
      expect(session.activeId()).toBe(3);
      expect(f.nativeElement.querySelector('dialog')).toBeNull();
      expect(session.mutating()).toBe(false);
    });
  });

  it('keeps the dialog open and shows formError when create fails', () => {
    const { f, session } = setup({
      createProject: () => throwError(() => ({ error: { message: '作成失敗' } })),
    });
    withDialogPolyfill(f, () => {
      f.componentInstance.openAdd();
      f.detectChanges();
      f.componentInstance.projectForm.controls.name.setValue('新規');
      f.detectChanges();
      (f.nativeElement.querySelector('dialog form') as HTMLFormElement).dispatchEvent(
        new Event('submit'),
      );
      f.detectChanges();
      expect(session.projects().map((p) => p.name)).toEqual(['メイン', '次']);
      expect(f.nativeElement.querySelector('dialog .form-error')?.textContent).toContain(
        '作成失敗',
      );
      expect(f.nativeElement.querySelector('dialog')).toBeTruthy();
    });
  });

  it('shows session error when switchTo returns EMPTY after create', () => {
    const { f, session } = setup();
    withDialogPolyfill(f, () => {
      vi.spyOn(session, 'switchTo').mockReturnValue(EMPTY);
      f.componentInstance.openAdd();
      f.detectChanges();
      f.componentInstance.projectForm.controls.name.setValue('新規');
      f.detectChanges();
      (f.nativeElement.querySelector('dialog form') as HTMLFormElement).dispatchEvent(
        new Event('submit'),
      );
      f.detectChanges();
      expect(session.projects().some((p) => p.name === '新規')).toBe(true);
      expect(f.nativeElement.querySelector('dialog')).toBeNull();
      expect(session.error()).toContain('切替できませんでした');
      expect(session.mutating()).toBe(false);
      expect(f.componentInstance.saving()).toBe(false);
    });
  });

  it('keeps the new project when switchTo fails after create', () => {
    const { f, session } = setup({
      patchBoardSettings: () => throwError(() => ({ error: { message: '切替失敗' } })),
    });
    withDialogPolyfill(f, () => {
      f.componentInstance.openAdd();
      f.detectChanges();
      f.componentInstance.projectForm.controls.name.setValue('新規');
      f.detectChanges();
      (f.nativeElement.querySelector('dialog form') as HTMLFormElement).dispatchEvent(
        new Event('submit'),
      );
      f.detectChanges();
      expect(session.projects().some((p) => p.name === '新規')).toBe(true);
      expect(session.activeId()).toBe(1);
      expect(session.error()).toContain('切替失敗');
      expect(f.nativeElement.querySelector('dialog')).toBeNull();
    });
  });

  it('reorders via move and rolls back draft on HTTP failure', () => {
    const { f, api, session } = setup({
      reorderProjects: vi.fn(() => throwError(() => ({ error: { message: '並び失敗' } }))),
    });
    f.componentInstance.move(0, 1);
    f.detectChanges();
    expect(api.reorderProjects).toHaveBeenCalledWith([2, 1]);
    expect(session.projects().map((p) => p.id)).toEqual([1, 2]);
    expect(f.componentInstance.list().map((p) => p.id)).toEqual([1, 2]);
    expect(session.error()).toContain('並び失敗');
  });

  it('does not reorder on EMPTY (busy)', () => {
    const { f, api, session } = setup();
    session.mutating.set(true);
    f.componentInstance.move(0, 1);
    expect(api.reorderProjects).not.toHaveBeenCalled();
  });

  it('prevents default on repeated Enter for move buttons (L-408)', () => {
    const { f, api } = setup();
    const moveSpy = vi.spyOn(f.componentInstance, 'move');
    const ups = [...f.nativeElement.querySelectorAll('[aria-label="上へ"]')] as HTMLButtonElement[];
    const repeat = new KeyboardEvent('keydown', {
      key: 'Enter',
      repeat: true,
      bubbles: true,
      cancelable: true,
    });
    ups[1].dispatchEvent(repeat);
    expect(repeat.defaultPrevented).toBe(true);
    expect(moveSpy).not.toHaveBeenCalled();
    expect(api.reorderProjects).not.toHaveBeenCalled();
  });

  it('moves on click without treating it as a key repeat', () => {
    const { f, api } = setup();
    const ups = [...f.nativeElement.querySelectorAll('[aria-label="上へ"]')] as HTMLButtonElement[];
    ups[1].click();
    expect(api.reorderProjects).toHaveBeenCalledWith([2, 1]);
  });

  describe('リポジトリ URL の設定', () => {
    let restore: () => void;
    beforeEach(() => { restore = stubDialog(); });
    afterEach(() => {
      TestBed.resetTestingModule();
      restore();
    });

    const url = 'https://github.com/acme/app';
    type Page = ReturnType<typeof setup>['f'];
    const host = (f: Page) => f.nativeElement as HTMLElement;
    const openers = (f: Page) => host(f).querySelectorAll<HTMLButtonElement>('.project-actions .repo-button');
    const dialog = (f: Page) => host(f).querySelector('dialog')!;
    const field = (f: Page) => dialog(f).querySelector('input')!;
    const save = (f: Page) => dialog(f).querySelector<HTMLButtonElement>('.primary')!;
    const press = (f: Page, button: HTMLButtonElement) => {
      button.click();
      f.detectChanges();
    };
    const edit = (f: Page, value: string) => {
      field(f).value = value;
      field(f).dispatchEvent(new Event('input'));
      f.detectChanges();
    };
    const enter = (el: HTMLElement, init: KeyboardEventInit = {}) => {
      const event = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true, ...init });
      el.dispatchEvent(event);
      return event;
    };

    it('一覧は読み取り専用。管理権限のない行でも専用ボタンからその行の URL を編集できる', () => {
      const { f, session, api } = setup({
        patchProject: vi.fn((_id, patch) => of({ ...projects[1], canManage: false, ...patch })),
      });
      session.projects.set([projects[0], { ...projects[1], canManage: false, repositoryUrl: url }]);
      f.detectChanges();
      expect(host(f).querySelector('.project-row input[type=url]')).toBeNull();
      expect([...host(f).querySelectorAll('.project-repo-value')].map(e => e.textContent?.trim()))
        .toEqual(['未設定', url]);
      expect([...openers(f)].map(e => e.getAttribute('aria-label'))).toEqual([
        'メイン のリポジトリ URL を変更', '次 のリポジトリ URL を変更',
      ]);
      press(f, openers(f)[1]);
      expect(dialog(f).textContent).toContain('次');
      expect(field(f).labels?.[0].textContent?.trim()).toBe('リポジトリ URL');
      expect(field(f).value).toBe(url);
      edit(f, 'https://example.org/new');
      press(f, save(f));
      expect(api.patchProject).toHaveBeenCalledExactlyOnceWith(2, { repositoryUrl: 'https://example.org/new' });
      expect(session.projects().map(p => p.repositoryUrl)).toEqual([null, 'https://example.org/new']);
      expect(session.activeId()).toBe(1);
    });

    it('閉じると入力を破棄し、元のボタンに戻る。対象が消えても再表示しない', () => {
      const { f, session, api } = setup();
      const first = openers(f)[0];
      press(f, first);
      edit(f, url);
      dialog(f).dispatchEvent(new Event('cancel', { cancelable: true }));
      f.detectChanges();
      expect(document.activeElement).toBe(first);
      press(f, openers(f)[1]);
      expect(field(f).value).toBe('');
      press(f, dialog(f).querySelector('button')!);
      press(f, first);
      expect(field(f).value).toBe('');
      session.projects.set([projects[1]]);
      f.detectChanges();
      session.projects.set(projects);
      f.detectChanges();
      expect(dialog(f)).toBeNull();
      expect(api.patchProject).not.toHaveBeenCalled();
    });

    it('同じ入力エラーを試行ごとに一度通知し、入力し直すと消す', () => {
      const { f, api } = setup();
      press(f, openers(f)[0]);
      edit(f, 'http://example.org');
      press(f, save(f));
      const alert = dialog(f).querySelector('[role=alert]')!;
      expect(alert.textContent).toContain('https で始まる URL');
      expect(field(f).getAttribute('aria-invalid')).toBe('true');
      expect(field(f).getAttribute('aria-describedby')?.split(' ')).toContain(alert.id);
      press(f, save(f));
      expect(host(f).querySelectorAll('[role=alert]')).toHaveLength(1);
      expect(dialog(f).querySelector('[role=alert]')).not.toBe(alert);
      edit(f, url);
      expect(field(f).hasAttribute('aria-invalid')).toBe(false);
      expect(host(f).querySelector('[role=alert]')).toBeNull();
      expect(api.patchProject).not.toHaveBeenCalled();
    });

    it('IME変換やキーリピートを除くEnterで保存し、空欄で消す', () => {
      const { f, api, session } = setup({
        patchProject: vi.fn((_id, patch) => of({ ...projects[0], repositoryUrl: patch.repositoryUrl || null })),
      });
      press(f, openers(f)[0]);
      edit(f, url);
      enter(field(f), { isComposing: true });
      enter(field(f), { keyCode: 229 });
      enter(field(f), { repeat: true });
      expect(enter(save(f), { repeat: true }).defaultPrevented).toBe(true);
      expect(api.patchProject).not.toHaveBeenCalled();
      enter(field(f));
      f.detectChanges();
      expect(api.patchProject).toHaveBeenCalledExactlyOnceWith(1, { repositoryUrl: url });
      expect(dialog(f)).toBeNull();
      expect(host(f).querySelector('.project-repo-value')?.textContent).toContain(url);
      expect(f.componentInstance.notice()).toContain('を保存しました');
      press(f, openers(f)[0]);
      expect(f.componentInstance.notice()).toBe('');
      edit(f, '   ');
      press(f, save(f));
      expect(api.patchProject).toHaveBeenLastCalledWith(1, { repositoryUrl: '' });
      expect(session.projects()[0].repositoryUrl).toBeNull();
      expect(f.componentInstance.notice()).toContain('を消しました');
      press(f, openers(f)[0]);
      press(f, save(f));
      expect(f.componentInstance.notice()).toContain('は空のままです');
    });

    it('更新が競合して値なしで完了しても、入力を残して再試行できる', () => {
      const patch = vi.fn(() => of({ ...projects[0], repositoryUrl: url }));
      const { f, session } = setup({ patchProject: patch });
      vi.spyOn(session, 'setRepositoryUrl').mockReturnValueOnce(EMPTY);
      press(f, openers(f)[0]);
      edit(f, url);
      press(f, save(f));
      expect(field(f).value).toBe(url);
      expect(field(f).readOnly).toBe(false);
      expect(dialog(f).querySelector('button')!.disabled).toBe(false);
      expect(patch).not.toHaveBeenCalled();
      press(f, save(f));
      expect(patch).toHaveBeenCalledTimes(1);
      expect(dialog(f)).toBeNull();
    });

    it('保存中の再送とEscを止め、失敗時は入力を残して再試行できる', () => {
      const pending = new Subject<Project>();
      const failure = { error: { message: '更新できません' } };
      const patch = vi.fn().mockReturnValueOnce(pending)
        .mockReturnValueOnce(throwError(() => failure))
        .mockReturnValueOnce(of({ ...projects[0], repositoryUrl: url }));
      const { f } = setup({ patchProject: patch });
      press(f, openers(f)[0]);
      edit(f, url);
      save(f).dispatchEvent(new MouseEvent('click', { detail: 2 }));
      expect(patch).not.toHaveBeenCalled();
      press(f, save(f));
      expect(field(f).readOnly).toBe(true);
      expect(save(f).disabled).toBe(false);
      expect(save(f).getAttribute('aria-disabled')).toBe('true');
      expect(dialog(f).querySelector('button')!.disabled).toBe(true);
      expect(dialog(f).dispatchEvent(new Event('cancel', { cancelable: true }))).toBe(false);
      press(f, save(f));
      enter(field(f));
      expect(patch).toHaveBeenCalledTimes(1);
      pending.error(failure);
      f.detectChanges();
      const first = dialog(f).querySelector('[role=alert]')!;
      expect(first.textContent).toContain('更新できません');
      press(f, save(f));
      expect(host(f).querySelectorAll('[role=alert]')).toHaveLength(1);
      expect(dialog(f).querySelector('[role=alert]')).not.toBe(first);
      expect(field(f).value).toBe(url);
      press(f, save(f));
      expect(dialog(f)).toBeNull();
      expect(host(f).querySelector('[role=alert]')).toBeNull();
    });
  });

  it('takes the notice back after a while, counted from the last one (#424)', () => {
    vi.useFakeTimers();
    try {
      const { f } = setup();
      const notice = f.componentInstance.notice;
      notice.set('一つ目');
      f.detectChanges();
      vi.advanceTimersByTime(2000);
      notice.set('二つ目');
      f.detectChanges();
      vi.advanceTimersByTime(2999);
      expect(notice()).toBe('二つ目');
      vi.advanceTimersByTime(1);
      expect(notice()).toBe('');
    } finally {
      vi.useRealTimers();
    }
  });

  it('takes the notice back when another action starts (#424)', () => {
    vi.spyOn(window, 'prompt').mockReturnValue('改名');
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const { f } = setup();
    const page = f.componentInstance;
    const actions = [
      () => page.rename(projects[0]),
      () => page.move(0, 1),
      () => f.nativeElement.querySelector('.page-heading button + button').click(),
      () => page.openAdd(),
    ];
    for (const act of actions) {
      page.notice.set('前の結果');
      act();
      expect(page.notice()).toBe('');
    }
  });

  it('aligns project row content in a two-column grid without manual indent (#450)', () => {
    const { f, session } = setup();
    session.projects.set([{ ...projects[0], platforms: ['Web', 'iOS'] }, projects[1]]);
    f.detectChanges();

    const row = (f.nativeElement as HTMLElement).querySelector('.project-row')!;
    const css = componentCss(row);
    expect(css('.project-row', 'display')).toBe('grid');
    expect(css('.project-row', 'grid-template-columns')).toBe('1.5rem minmax(0px, 1fr)');
    expect(css('.project-row', 'align-items')).toBe('start');
    expect(css('.drag-handle', 'grid-column')).toBe('1');
    expect(css('.drag-handle', 'grid-row')).toBe('1');
    expect(css('.project-main', 'grid-column')).toBe('2');
    expect(css('.project-platform-labels', 'grid-column')).toBe('2');
    expect(css('.project-platform-labels', 'padding')).toBe('0px');
    expect(css('.project-platform-labels', 'padding-left')).toBe('0px');
    expect(css('.project-actions', 'grid-column')).toBe('2');
    expect(css('.project-actions', 'min-width')).toBe('0px');
    expect(css('.project-row > app-project-members', 'grid-column')).toBe('2');
    expect(css('.project-row > app-project-members', 'min-width')).toBe('0px');
  });
});
