import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Observable, of, Subject, throwError } from 'rxjs';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { routes } from './app.routes';
import { AuthSession } from './auth-session';
import type { ProjectTechDoc, ProjectTechFields } from './models';
import { ProjectSession } from './project-session';
import { ProjectTechPage } from './project-tech';

const written: ProjectTechDoc = {
  techStack: '## 言語\n- Go\n- [Angular](https://angular.dev)',
  infrastructure: 'Cloud Run（#12）',
  environments: '',
  notes: 'メモ',
  version: 3,
  updatedAt: '2026-12-26T00:00:00Z',
};
const empty: ProjectTechDoc = {
  techStack: '',
  infrastructure: '',
  environments: '',
  notes: '',
  version: 0,
  updatedAt: null,
};
const DISCARD = '未保存の変更があります。変更を破棄しますか？';
const LEAVE = '未保存の変更があります。変更を破棄して移動しますか？';

describe('ProjectTechPage', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  /** The real routes, with project 1 active. */
  async function setup(extra: Record<string, unknown> = {}, url = '/projects/2/tech') {
    const api = {
      projectTechDoc: vi.fn((_id: number): Observable<ProjectTechDoc> => of(written)),
      saveProjectTechDoc: vi.fn(
        (_id: number, body: ProjectTechFields & { version: number }): Observable<ProjectTechDoc> =>
          of({ ...body, version: body.version + 1, updatedAt: '2026-12-27T00:00:00Z' }),
      ),
      itemTitles: vi.fn(() => of({ items: [{ number: 12, title: '移設' }] })),
      listProjects: vi.fn(() => of({ projects: [] })),
      listReceivedInvitations: vi.fn(() => of({ invitations: [] })),
      ...extra,
    };
    const user = { id: 1, loginName: 'a', displayName: 'A', role: 'admin', disabled: false };
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes),
        { provide: Api, useValue: api },
        {
          provide: AuthSession,
          useValue: {
            user: () => user,
            status: () => 'authenticated',
            loadError: () => '',
            isAdmin: () => true,
            ensureMe: () => of(user),
          },
        },
      ],
    });
    const session = TestBed.inject(ProjectSession);
    session.projects.set([
      { id: 1, name: 'メイン', position: 0 },
      { id: 2, name: '次', position: 1 },
    ]);
    session.activeId.set(1);
    session.bootstrapped.set(true);
    const harness = await RouterTestingHarness.create();
    const page = await harness.navigateByUrl(url, ProjectTechPage);
    const el = harness.routeNativeElement!;
    document.body.append(harness.fixture.nativeElement); // focus works only in the document
    const field = (key: keyof ProjectTechFields) =>
      el.querySelector<HTMLTextAreaElement>('#tech-' + key)!;
    const button = (name: string) =>
      [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === name)!;
    return {
      api,
      session,
      harness,
      page,
      el,
      field,
      button,
      click(name: string) {
        button(name).click();
        harness.detectChanges();
      },
      type(key: keyof ProjectTechFields, value: string) {
        field(key).value = value;
        field(key).dispatchEvent(new Event('input'));
        harness.detectChanges();
      },
      /** Whether closing the tab now would ask first. */
      asksOnClose() {
        const event = new Event('beforeunload', { cancelable: true });
        window.dispatchEvent(event);
        return event.defaultPrevented;
      },
    };
  }

  it('shows what is written, with its formatting, for the project of the URL', async () => {
    const { api, el, session, harness } = await setup();
    expect(api.projectTechDoc).toHaveBeenCalledExactlyOnceWith(2);
    expect(el.querySelector('h1')!.textContent).toContain('技術情報');
    expect(el.querySelector('.project-name')!.textContent).toBe('次');
    const sections = [...el.querySelectorAll('.tech-section')];
    expect(sections.map((s) => s.querySelector('h2')!.textContent)).toEqual([
      '技術スタック',
      'インフラ',
      '環境',
      'その他',
    ]);
    expect([...sections[0].querySelectorAll('li')].map((li) => li.textContent!.trim())).toEqual([
      'Go',
      'Angular',
    ]);
    // One level below the heading of the section, which is an h2.
    expect(sections[0].querySelector('.rich-heading')!.tagName).toBe('H4');
    expect(sections[0].querySelector('a')!.href).toBe('https://angular.dev/');
    await vi.waitFor(() => {
      harness.detectChanges();
      expect(sections[1].querySelector('a')).not.toBeNull();
    });
    expect(api.itemTitles).toHaveBeenCalledWith(2, [12]);
    const item = new URL(sections[1].querySelector('a')!.href);
    expect(item.pathname).toBe('/items/12');
    expect(['2', '次']).toContain(item.searchParams.get('project'));
    expect(sections[2].textContent).toContain('未記入');
    expect(session.activeId()).toBe(1);
  });

  it('saves the four fields together with the version they were read at', async () => {
    const { api, el, field, click, type } = await setup();
    click('編集');
    await vi.waitFor(() => expect(document.activeElement).toBe(field('techStack')));
    expect(el.textContent).toContain('パスワードや API キーなどの秘密の値は書かないでください');
    expect(field('techStack').value).toBe(written.techStack);
    type('environments', '本番');
    click('保存');
    expect(api.saveProjectTechDoc).toHaveBeenCalledExactlyOnceWith(2, {
      techStack: written.techStack,
      infrastructure: written.infrastructure,
      environments: '本番',
      notes: 'メモ',
      version: 3,
    });
    expect(el.querySelector('.tech-form')).toBeNull();
    expect(el.textContent).toContain('保存しました。');
    expect(el.querySelectorAll('.tech-section')[2].textContent).toContain('本番');
    await vi.waitFor(() => expect(document.activeElement?.textContent).toBe('編集'));
    // The next save goes on from the new version.
    click('編集');
    expect(el.textContent).not.toContain('保存しました。');
    type('notes', '');
    click('保存');
    expect(api.saveProjectTechDoc.mock.lastCall![1]).toMatchObject({ notes: '', version: 4 });
  });

  it('writes the first document', async () => {
    const { api, click, type } = await setup({ projectTechDoc: () => of(empty) });
    click('編集');
    type('techStack', 'Go');
    click('保存');
    expect(api.saveProjectTechDoc.mock.lastCall![1]).toMatchObject({ techStack: 'Go', version: 0 });
  });

  it('counts the limit in code points', async () => {
    const { api, el, field, click, type } = await setup();
    click('編集');
    type('notes', '😀'.repeat(10001));
    expect(el.querySelector('#tech-notes-error')!.textContent).toContain('10,000文字以内');
    expect(field('notes').getAttribute('aria-invalid')).toBe('true');
    click('保存');
    expect(api.saveProjectTechDoc).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(field('notes'));
    expect(field('notes').getAttribute('aria-describedby')).toBe('tech-notes-error');
    type('notes', '😀'.repeat(10000));
    expect(el.querySelector('#tech-notes-error')).toBeNull();
    click('保存');
    expect(api.saveProjectTechDoc).toHaveBeenCalledOnce();
  });

  it('asks before unsaved changes are lost, and only then', async () => {
    const { api, el, page, click, type, asksOnClose } = await setup();
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const unsaved = () => el.textContent!.includes('未保存の変更があります。');
    click('編集');
    expect([unsaved(), asksOnClose(), page.canLeave()]).toEqual([false, false, true]);
    type('notes', '変えた');
    expect([unsaved(), asksOnClose()]).toEqual([true, true]);
    expect(confirm).not.toHaveBeenCalled();
    expect(page.canLeave()).toBe(false);
    expect(confirm).toHaveBeenLastCalledWith(LEAVE);
    click('キャンセル');
    expect(confirm).toHaveBeenLastCalledWith(DISCARD);
    expect(page.draft()!.notes).toBe('変えた');

    type('notes', 'メモ'); // back to what is saved
    confirm.mockClear();
    expect([unsaved(), asksOnClose(), page.canLeave()]).toEqual([false, false, true]);
    click('キャンセル');
    expect(el.querySelector('.tech-form')).toBeNull();
    expect(confirm).not.toHaveBeenCalled();

    click('編集');
    type('notes', '捨てる');
    confirm.mockReturnValue(true);
    click('キャンセル');
    expect(el.querySelectorAll('.tech-section')[3].textContent).toContain('メモ');
    click('編集');
    expect(page.draft()!.notes).toBe('メモ');
    click('保存'); // nothing to save
    expect(el.querySelector('.tech-form')).toBeNull();
    expect(api.saveProjectTechDoc).not.toHaveBeenCalled();
  });

  it('keeps the draft when saving fails, and does not save twice at once', async () => {
    const reply = new Subject<ProjectTechDoc>();
    const { api, el, field, page, harness, button, click, type } = await setup({
      saveProjectTechDoc: vi.fn(() => reply),
    });
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true);
    click('編集');
    type('notes', '残す');
    click('保存');
    expect(button('保存中…').getAttribute('aria-disabled')).toBe('true');
    expect(field('notes').readOnly).toBe(true);
    click('保存中…');
    click('キャンセル');
    expect(api.saveProjectTechDoc).toHaveBeenCalledOnce();
    expect(el.querySelector('.tech-form')).not.toBeNull();
    expect(confirm).not.toHaveBeenCalled();
    page.canLeave();
    expect(confirm).toHaveBeenLastCalledWith(expect.stringContaining('保存中です。'));
    reply.error({ status: 500, error: { message: '処理に失敗しました。' } });
    harness.detectChanges();
    click('保存'); // the subject has failed for good, so this fails at once
    expect(api.saveProjectTechDoc).toHaveBeenCalledTimes(2);
    expect(el.querySelector('.form-error')!.textContent).toContain('処理に失敗しました。');
    expect(field('notes').value).toBe('残す');
    expect(field('notes').readOnly).toBe(false);
  });

  it('merges what someone else saved, and the next save keeps both', async () => {
    const current: ProjectTechDoc = {
      ...written,
      environments: '相手の環境',
      notes: '相手のメモ',
      version: 4,
    };
    const save = vi
      .fn((_id: number, body: ProjectTechFields & { version: number }) =>
        of<ProjectTechDoc>({ ...body, version: 5, updatedAt: null }),
      )
      .mockImplementationOnce(() =>
        throwError(() => ({
          status: 409,
          error: { message: 'ほかの人が先に保存しました。', current },
        })),
      );
    const { el, field, click, type } = await setup({ saveProjectTechDoc: save });
    click('編集');
    type('techStack', '自分の技術');
    type('notes', '自分のメモ');
    click('保存');
    expect(el.querySelector('.form-error')!.textContent).toContain('ほかの人が先に保存しました。');
    expect(field('techStack').value).toBe('自分の技術');
    expect(field('environments').value).toBe('相手の環境');
    expect(field('notes').value).toBe('自分のメモ');
    const theirs = [...el.querySelectorAll('.theirs')];
    expect(theirs.map((t) => t.querySelector('pre')!.textContent)).toEqual(['相手のメモ']);
    expect(theirs[0].getAttribute('aria-label')).toBe('その他：ほかの人が保存した内容');
    expect(theirs[0].getAttribute('tabindex')).toBe('0');
    const description = field('notes').getAttribute('aria-describedby')!;
    expect(el.querySelector('#' + description)!.textContent).toBe('ほかの人が保存した内容');
    expect(field('techStack').getAttribute('aria-describedby')).toBeNull();
    expect(el.textContent).toContain('未保存の変更があります。');
    click('保存');
    expect(save).toHaveBeenLastCalledWith(2, {
      techStack: '自分の技術',
      infrastructure: written.infrastructure,
      environments: '相手の環境',
      notes: '自分のメモ',
      version: 4,
    });
    expect(el.querySelector('.tech-form')).toBeNull();
  });

  it('keeps up with a second conflict, and forgets both after a cancel', async () => {
    const conflict = (current: ProjectTechDoc) => () =>
      throwError(() => ({ status: 409, error: { message: '競合', current } }));
    const first = {
      ...written,
      techStack: '同じ変更',
      infrastructure: '',
      notes: '一',
      version: 4,
    };
    const save = vi
      .fn((): Observable<ProjectTechDoc> => of(written))
      .mockImplementationOnce(conflict(first))
      .mockImplementationOnce(conflict({ ...first, notes: '二', version: 5 }));
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    const { el, page, field, click, type } = await setup({ saveProjectTechDoc: save });
    const shown = () => [...el.querySelectorAll('.theirs pre')].map((pre) => pre.textContent);
    click('編集');
    type('techStack', '同じ変更');
    type('infrastructure', '自分のインフラ');
    type('notes', '自分のメモ');
    click('保存');
    expect(shown()).toEqual(['（空）', '一']); // both made the same change to the first field
    click('保存');
    expect(shown()).toEqual(['（空）', '二']); // the first conflict is still to be looked at
    expect(page.base()!.version).toBe(5);
    click('キャンセル');
    click('編集');
    expect(shown()).toEqual([]);
    expect(field('notes').value).toBe('二');
  });

  it('names a project that is not in the list by its id', async () => {
    const { el } = await setup({}, '/projects/9/tech');
    expect(el.querySelector('.project-name')!.textContent).toBe('プロジェクト #9');
  });

  it('does not show a failed load as an empty page', async () => {
    const load = vi
      .fn((): Observable<ProjectTechDoc> => of(written))
      .mockImplementationOnce(() =>
        throwError(() => ({ status: 404, error: { message: 'プロジェクトが見つかりません。' } })),
      );
    const { el, button, click } = await setup({ projectTechDoc: load });
    expect(el.querySelector('[role=alert]')!.textContent).toContain(
      'プロジェクトが見つかりません。',
    );
    expect(button('編集')).toBeUndefined();
    expect(el.textContent).not.toContain('未記入');
    button('再試行').focus();
    click('再試行');
    expect(document.activeElement).toBe(el.querySelector('h1'));
    expect(el.querySelectorAll('.tech-section')).toHaveLength(4);
    expect(el.querySelector('[role=alert]')).toBeNull();
  });

  it('refuses an id that is not one', async () => {
    const { api, el, button } = await setup({}, '/projects/02/tech');
    expect(el.textContent).toContain('指定のプロジェクトが見つかりません。');
    expect(button('再試行')).toBeUndefined();
    expect(api.projectTechDoc).not.toHaveBeenCalled();
  });

  it('starts over for another project, after asking', async () => {
    const replies = new Map([1, 2].map((id) => [id, new Subject<ProjectTechDoc>()]));
    const { page, el, harness, click, type } = await setup({
      projectTechDoc: vi.fn((id: number) => replies.get(id)!),
    });
    const router = TestBed.inject(Router);
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false);
    replies.get(2)!.next(written);
    harness.detectChanges();
    click('編集');
    type('notes', '編集中');
    await router.navigateByUrl('/projects/1/tech');
    expect(confirm).toHaveBeenLastCalledWith(LEAVE);
    expect([router.url, page.draft()!.notes]).toEqual(['/projects/2/tech', '編集中']);

    confirm.mockReturnValue(true);
    await router.navigateByUrl('/projects/1/tech');
    harness.detectChanges();
    expect(harness.routeDebugElement!.componentInstance).toBe(page); // the same one, reused
    expect(el.querySelector('.project-name')!.textContent).toBe('メイン');
    expect([page.base(), page.draft()]).toEqual([null, null]);
    replies.get(2)!.next(written); // late
    expect(page.base()).toBeNull();
    replies.get(1)!.next({ ...empty, notes: 'メインのメモ' });
    harness.detectChanges();
    expect(el.textContent).toContain('メインのメモ');
  });

  it('ignores a save that ends after moving to another project', async () => {
    const reply = new Subject<ProjectTechDoc>();
    const { page, click, type } = await setup({
      projectTechDoc: vi.fn((id: number) => of(id === 2 ? written : empty)),
      saveProjectTechDoc: vi.fn(() => reply),
    });
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    click('編集');
    type('notes', '保存中');
    click('保存');
    await TestBed.inject(Router).navigateByUrl('/projects/1/tech');
    reply.next({ ...written, notes: '保存中', version: 4 });
    expect(page.base()).toEqual(empty);
    expect([page.saving(), page.notice()]).toEqual([false, '']);
  });

  it('ends a save under way when the page is left', async () => {
    const reply = new Subject<ProjectTechDoc>();
    const { harness, click, type } = await setup({ saveProjectTechDoc: vi.fn(() => reply) });
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    click('編集');
    type('notes', '保存中');
    click('保存');
    expect(reply.observed).toBe(true);
    harness.fixture.destroy();
    expect(reply.observed).toBe(false);
  });
});
