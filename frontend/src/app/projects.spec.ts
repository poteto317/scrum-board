import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';
import { EMPTY, of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { UserPublic } from './auth';
import { ProjectInvitations } from './project-invitations';
import { ProjectPlatforms } from './project-platforms';
import { Project } from './models';
import { ProjectSession } from './project-session';
import { ProjectsPage } from './projects';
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

  it('offers a labelled platform group only to project managers', () => {
    const { f, session } = setup();
    session.projects.set([
      { ...projects[0], platforms: ['Windows'] },
      { ...projects[1], canManage: false },
    ]);
    f.detectChanges();
    const groups = (f.nativeElement as HTMLElement).querySelectorAll('app-project-platforms fieldset');
    expect(groups).toHaveLength(1);
    expect(groups[0].querySelector('legend')?.textContent).toContain('メイン の対象環境');
    const boxes = Array.from(groups[0].querySelectorAll('input'));
    expect(boxes.map((box) => box.labels?.[0].textContent?.trim())).toEqual([
      'Web', 'Android', 'iOS', 'iPadOS', 'Windows', 'Mac', 'Linux',
    ]);
    expect(boxes.filter((box) => box.checked).map((box) => box.value)).toEqual(['Windows']);
  });

  it('saves iPadOS and Linux independently of an existing iOS selection', () => {
    const patch = vi.fn((_id: number, changes: Partial<Project>) => of({ ...projects[0], ...changes }));
    const { f, session } = setup({ patchProject: patch });
    session.projects.set([{ ...projects[0], platforms: ['iOS', 'Mac'] }]);
    f.detectChanges();
    const editor = (f.nativeElement as HTMLElement).querySelector('app-project-platforms')!;
    const box = (name: string) => editor.querySelector<HTMLInputElement>(`input[value="${name}"]`)!;
    const save = editor.querySelector('button')!;

    box('Linux').click();
    box('iPadOS').click();
    f.detectChanges();
    save.click();
    f.detectChanges();
    expect(patch).toHaveBeenCalledWith(1, { platforms: ['iOS', 'iPadOS', 'Mac', 'Linux'] });

    box('iOS').click();
    f.detectChanges();
    save.click();
    f.detectChanges();
    expect(patch).toHaveBeenLastCalledWith(1, { platforms: ['iPadOS', 'Mac', 'Linux'] });
    expect(box('iOS').checked).toBe(false);
    expect(box('iPadOS').checked).toBe(true);
  });

  it('keeps drafts separate, retries failures, prevents duplicate saves and supports clearing', () => {
    const pending = new Subject<never>();
    const patch = vi.fn().mockReturnValueOnce(pending)
      .mockReturnValueOnce(of({ ...projects[0], platforms: ['Web', 'Mac'] }))
      .mockReturnValueOnce(of({ ...projects[0], platforms: [] }));
    const { f, session } = setup({ patchProject: patch });
    const host = f.nativeElement as HTMLElement;
    const box = (row: number, name: string) =>
      host.querySelectorAll<HTMLInputElement>(`app-project-platforms input[value="${name}"]`)[row];
    const save = host.querySelector<HTMLButtonElement>('button[aria-label="メイン の対象環境を保存"]')!;
    box(0, 'Mac').click();
    box(0, 'Web').click();
    box(1, 'Android').click();
    f.detectChanges();
    expect(session.projects()[0].platforms).toBeUndefined();
    save.click();
    save.click();
    f.detectChanges();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch).toHaveBeenCalledWith(1, { platforms: ['Web', 'Mac'] });
    expect(box(1, 'Android').matches(':disabled')).toBe(true);
    pending.error({ error: { message: '更新できません' } });
    f.detectChanges();
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('更新できません');
    expect(box(0, 'Mac').checked).toBe(true);
    expect(session.projects()[0].platforms).toBeUndefined();
    save.click();
    f.detectChanges();
    expect(session.projects()[0].platforms).toEqual(['Web', 'Mac']);
    expect(box(1, 'Android').checked).toBe(true);
    box(0, 'Web').click();
    box(0, 'Mac').click();
    f.detectChanges();
    save.click();
    f.detectChanges();
    expect(patch).toHaveBeenLastCalledWith(1, { platforms: [] });
    expect(session.projects()[0].platforms).toEqual([]);
    expect(box(1, 'Android').checked).toBe(true);
  });

  it('finishes a platform save after leaving the page without notifying the destroyed editor', () => {
    const pending = new Subject<Project>();
    const { f, session } = setup({ patchProject: () => pending });
    const editor = f.debugElement.query(By.directive(ProjectPlatforms));
    const host = editor.nativeElement as HTMLElement;
    host.querySelector<HTMLInputElement>('input[value="Web"]')!.click();
    f.detectChanges();
    host.querySelector('button')!.click();
    expect(session.mutating()).toBe(true);
    const notice = vi.spyOn((editor.componentInstance as ProjectPlatforms).notice, 'emit');
    f.destroy();
    pending.next({ ...projects[0], platforms: ['Web'] });
    pending.complete();
    expect(notice).not.toHaveBeenCalled();
    expect(session.projects()[0].platforms).toEqual(['Web']);
    expect(session.mutating()).toBe(false);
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

  it('offers delete only for a project the user manages', () => {
    const { f, session } = setup();
    session.projects.set([projects[0], { ...projects[1], canManage: false }]);
    f.detectChanges();
    const rows = [...f.nativeElement.querySelectorAll('.project-row')] as HTMLElement[];
    expect(rows.map((row) => row.textContent?.includes('削除'))).toEqual([true, false]);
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

  it('ignores key repeat on delete before confirm', () => {
    const { f } = setup();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
    const del = [...f.nativeElement.querySelectorAll('button')].find(
      (b) => b.textContent?.trim() === '削除',
    ) as HTMLButtonElement;
    del.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true }));
    expect(confirm).not.toHaveBeenCalled();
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

  it('keeps the project and shows the server message when delete returns 409', () => {
    const { f, session } = setup({
      deleteProject: () =>
        throwError(() => ({
          status: 409,
          error: { message: 'アイテムがあるため削除できません' },
        })),
    });
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
    f.componentInstance.delete(projects[0]);
    f.detectChanges();
    expect(confirm.mock.calls[0][0]).toContain('このプロジェクトのラベルとステータスも消えます。');
    expect(session.projects()).toHaveLength(2);
    expect(session.error()).toContain('削除できません');
  });

  it('names the URL field without naming a service (#421)', () => {
    const { f } = setup();
    const host = f.nativeElement as HTMLElement;
    expect(host.querySelector('label[for="project-repo-1"]')?.textContent).toBe('リポジトリ URL');
  });

  it('tells the URL fields and their save buttons apart by project (#423)', () => {
    const { f } = setup();
    const host = f.nativeElement as HTMLElement;
    const names = [...host.querySelectorAll('.project-repo-row input')].map((input) =>
      input
        .getAttribute('aria-labelledby')
        ?.split(' ')
        .map((id) => host.querySelector(`#${id}`)?.textContent)
        .join(' '),
    );
    expect(names).toEqual(['メイン リポジトリ URL', '次 リポジトリ URL']);
    const buttons = [...host.querySelectorAll('.project-repo-row button')];
    expect(buttons.map((button) => button.getAttribute('aria-label'))).toEqual([
      'メイン のリポジトリ URL を保存',
      '次 のリポジトリ URL を保存',
    ]);
  });

  it('ties the URL error to the field of its project until the user edits it (#423)', () => {
    const { f } = setup();
    const host = f.nativeElement as HTMLElement;
    const [first, second] = host.querySelectorAll<HTMLInputElement>('.project-repo-row input');
    const state = (input: HTMLInputElement) => [
      input.getAttribute('aria-invalid'),
      input.getAttribute('aria-describedby'),
    ];
    expect(state(first)).toEqual([null, null]);

    f.componentInstance.onRepoDraft(1, 'http://github.com/acme/app');
    f.componentInstance.saveRepositoryUrl(projects[0]);
    f.detectChanges();
    expect(state(first)).toEqual(['true', 'project-repo-error-1']);
    expect(host.querySelector('#project-repo-error-1')?.textContent).toContain(
      'https で始まる URL',
    );
    expect(state(second)).toEqual([null, null]);

    f.componentInstance.onRepoDraft(1, 'https://github.com/acme/app');
    f.detectChanges();
    expect(state(first)).toEqual([null, null]);
  });

  const pressEnter = (input: HTMLInputElement, init: KeyboardEventInit = {}) => {
    const event = new KeyboardEvent('keydown', { key: 'Enter', cancelable: true, ...init });
    input.dispatchEvent(event);
    return event;
  };

  it('saves the URL with Enter, but not while an IME converts or the key repeats (#424)', () => {
    const { f, api } = setup();
    const input = (f.nativeElement as HTMLElement).querySelector<HTMLInputElement>(
      '#project-repo-1',
    )!;
    f.componentInstance.onRepoDraft(1, 'https://github.com/acme/app');
    pressEnter(input, { isComposing: true });
    pressEnter(input, { keyCode: 229 });
    pressEnter(input, { repeat: true });
    expect(api.patchProject).not.toHaveBeenCalled();

    pressEnter(input);
    expect(api.patchProject).toHaveBeenCalledExactlyOnceWith(1, {
      repositoryUrl: 'https://github.com/acme/app',
    });
  });

  it('says that the URL was saved or removed, and takes it back on the next save or edit (#424)', () => {
    const saved = { id: 1, name: 'メイン', position: 0, repositoryUrl: null, canManage: true };
    let reply = new Subject<typeof saved>();
    const { f } = setup({ patchProject: vi.fn(() => (reply = new Subject())) });
    const page = f.componentInstance;
    const status = () => {
      f.detectChanges();
      return (f.nativeElement as HTMLElement).querySelector('[role="status"]')?.textContent?.trim();
    };

    page.onRepoDraft(1, 'https://github.com/acme/app');
    page.saveRepositoryUrl(projects[0]);
    expect(status()).toBe('');
    reply.next(saved);
    expect(status()).toBe('「メイン」のリポジトリ URL を保存しました。');

    page.onRepoDraft(1, '');
    expect(status()).toBe('');
    page.saveRepositoryUrl({ ...projects[0], repositoryUrl: 'https://github.com/acme/app' });
    reply.next(saved);
    expect(status()).toBe('「メイン」のリポジトリ URL を消しました。');

    page.saveRepositoryUrl(projects[0]);
    reply.next(saved);
    expect(status()).toBe('「メイン」のリポジトリ URL は空のままです。');

    page.saveRepositoryUrl(projects[0]);
    expect(status()).toBe('');
    reply.error(new Error('x'));
    expect(status()).toBe('');
  });

  it('shows the same URL error as a new alert, so that it is read again (#424)', () => {
    const { f } = setup();
    const save = () => {
      f.componentInstance.saveRepositoryUrl(projects[0]);
      f.detectChanges();
      return (f.nativeElement as HTMLElement).querySelectorAll('.project-repo-error');
    };
    f.componentInstance.onRepoDraft(1, 'http://github.com/acme/app');
    const [first] = save();
    f.detectChanges();
    const again = save();
    expect(again).toHaveLength(1);
    expect(again[0]).not.toBe(first);
    expect(again[0].textContent).toBe(first.textContent);
  });

  it('keeps the URL field and its button focusable while saving, and ignores them (#424)', () => {
    const reply = new Subject<never>();
    const { f, api } = setup({ patchProject: vi.fn(() => reply) });
    const row = (f.nativeElement as HTMLElement).querySelector('.project-repo-row')!;
    const input = row.querySelector('input')!;
    const button = row.querySelector('button')!;
    const state = () => {
      f.detectChanges();
      return [
        input.disabled,
        input.readOnly,
        button.disabled,
        button.getAttribute('aria-disabled'),
      ];
    };
    expect(state()).toEqual([false, false, false, null]);

    button.click();
    expect(state()).toEqual([false, true, false, 'true']);
    button.click();
    pressEnter(input);
    expect(api.patchProject).toHaveBeenCalledTimes(1);

    reply.error(new Error('x'));
    expect(state()).toEqual([false, false, false, null]);
  });

  it('does not save again while the key is held on the save button (#424)', () => {
    const { f } = setup();
    const button = (f.nativeElement as HTMLElement).querySelector('.project-repo-row button')!;
    const prevented = (repeat: boolean) => {
      const event = new KeyboardEvent('keydown', { key: 'Enter', repeat, cancelable: true });
      button.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(prevented(false)).toBe(false);
    expect(prevented(true)).toBe(true);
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
      () => page.delete(projects[0]),
      () => page.openAdd(),
    ];
    for (const act of actions) {
      page.notice.set('前の結果');
      act();
      expect(page.notice()).toBe('');
    }
  });

  it('saves repositoryUrl and clears it when blank (#292)', () => {
    const { f, api, session } = setup({
      patchProject: vi.fn(() =>
        of({ id: 1, name: 'メイン', position: 0, repositoryUrl: 'https://github.com/acme/app' }),
      ),
    });
    f.componentInstance.onRepoDraft(1, 'https://github.com/acme/app');
    f.componentInstance.saveRepositoryUrl(projects[0]);
    f.detectChanges();
    expect(api.patchProject).toHaveBeenCalledWith(1, {
      repositoryUrl: 'https://github.com/acme/app',
    });
    expect(session.projects()[0].repositoryUrl).toBe('https://github.com/acme/app');

    (api.patchProject as ReturnType<typeof vi.fn>).mockReturnValueOnce(
      of({ id: 1, name: 'メイン', position: 0, repositoryUrl: null }),
    );
    f.componentInstance.onRepoDraft(1, '   ');
    f.componentInstance.saveRepositoryUrl({
      id: 1,
      name: 'メイン',
      position: 0,
      repositoryUrl: 'https://github.com/acme/app',
    });
    f.detectChanges();
    expect(api.patchProject).toHaveBeenCalledWith(1, { repositoryUrl: '' });
    expect(session.projects()[0].repositoryUrl).toBeNull();
  });

  it('shows a local validation error for invalid repositoryUrl without calling the API (#292)', () => {
    const { f, api } = setup();
    f.componentInstance.onRepoDraft(1, 'http://github.com/acme/app');
    f.componentInstance.saveRepositoryUrl(projects[0]);
    f.detectChanges();
    expect(api.patchProject).not.toHaveBeenCalled();
    expect(f.componentInstance.repoErrors()[1].message).toContain('https');
  });

  it('renders the URL error as a direct child of the row, outside the name column (#378)', () => {
    const { f } = setup();
    f.componentInstance.onRepoDraft(1, 'http://github.com/acme/app');
    f.componentInstance.saveRepositoryUrl(projects[0]);
    f.detectChanges();
    const host = f.nativeElement as HTMLElement;
    expect(host.querySelectorAll('.project-row > .project-repo-error')).toHaveLength(1);
  });
});
