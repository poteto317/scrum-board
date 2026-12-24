import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { AuthSession } from './auth-session';
import { TestBed } from '@angular/core/testing';
import { HttpHeaders, HttpResponse } from '@angular/common/http';
import { BehaviorSubject, of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectSession } from './project-session';
import { isAllowedDrawMyMapEmbedUrl } from './draw-my-map-embed';
import {
  Roadmap,
  defaultRoadmapExportFilename,
  roadmapExportFilenameFromDisposition,
} from './roadmap';

describe('roadmap export helpers', () => {
  it('parses Content-Disposition filename', () => {
    expect(
      roadmapExportFilenameFromDisposition('attachment; filename="roadmap-1-20261130.json"'),
    ).toBe('roadmap-1-20261130.json');
    expect(roadmapExportFilenameFromDisposition(null)).toBeNull();
  });

  it('builds default export filename', () => {
    expect(defaultRoadmapExportFilename(42)).toMatch(/^roadmap-42-\d{8}\.json$/);
  });

  it('allows only https paths with /share/', () => {
    expect(isAllowedDrawMyMapEmbedUrl('https://draw-my-map.example/share/abc')).toBe(true);
    expect(isAllowedDrawMyMapEmbedUrl('https://evil.example/share/hijack')).toBe(false);
    expect(isAllowedDrawMyMapEmbedUrl('https://evil.example/?q=/share/')).toBe(false);
    expect(isAllowedDrawMyMapEmbedUrl('https://evil.example/#/share/x')).toBe(false);
    expect(isAllowedDrawMyMapEmbedUrl('https://draw-my-map@evil.example/share/x')).toBe(false);
    expect(isAllowedDrawMyMapEmbedUrl('http://draw-my-map.example/share/x')).toBe(false);
  });
});

describe('Roadmap page', () => {
  let routeQuery = new BehaviorSubject(convertToParamMap({}));

  beforeEach(() => {
    routeQuery = new BehaviorSubject(convertToParamMap({}));
  });

  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(apiOverrides: Record<string, unknown> = {}, authOverrides: Record<string, unknown> = {}) {
    const embedUrl = 'https://draw-my-map.example/share/abc';
    const api = {
      getRoadmapEmbed: vi.fn(() => of({ embedUrl })),
      patchProject: vi.fn(() =>
        of({ id: 1, name: 'メイン', position: 0, roadmapView: 'members', roadmapEdit: 'members' }),
      ),
      downloadRoadmapExport: vi.fn(() =>
        of(
          new HttpResponse({
            body: new Blob(['{"version":3}'], { type: 'application/json' }),
            headers: new HttpHeaders({
              'Content-Disposition': 'attachment; filename="roadmap-1-20261130.json"',
            }),
          }),
        ),
      ),
      ...apiOverrides,
    };
    TestBed.configureTestingModule({
      imports: [Roadmap],
      providers: [
        provideRouter([{ path: 'roadmap', component: Roadmap }]),
        { provide: Api, useValue: api },
        {
          provide: AuthSession,
          useValue: {
            user: () => ({ id: 1, role: 'admin' }),
            isAdmin: () => true,
            ...authOverrides,
          },
        },
        {
          provide: ActivatedRoute,
          useValue: { queryParamMap: routeQuery },
        },
      ],
    });
    const f = TestBed.createComponent(Roadmap);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    session.projects.set([
      { id: 1, name: 'メイン', position: 0, roadmapView: 'members', roadmapEdit: 'members' },
    ]);
    session.bootstrapped.set(true);
    f.detectChanges();
    return {
      f,
      session,
      api,
      getRoadmapEmbed: api.getRoadmapEmbed as ReturnType<typeof vi.fn>,
      patchProject: api.patchProject as ReturnType<typeof vi.fn>,
      downloadRoadmapExport: api.downloadRoadmapExport as ReturnType<typeof vi.fn>,
    };
  }

  it('shows not found for an unresolved project name, then loads once it becomes an id', () => {
    routeQuery.next(convertToParamMap({ project: 'old-name' }));
    const { f, getRoadmapEmbed } = setup();
    expect(getRoadmapEmbed).not.toHaveBeenCalled();
    expect(f.nativeElement.textContent).toContain('指定のプロジェクトが見つかりません。');
    expect(f.nativeElement.querySelector('.state-panel button')).toBeNull();
    routeQuery.next(convertToParamMap({ project: '1' }));
    f.detectChanges();
    expect(getRoadmapEmbed).toHaveBeenCalledWith(1);
  });

  it('keeps the active project out of reach while the project name is unresolved', () => {
    routeQuery.next(convertToParamMap({ project: 'old-name' }));
    const { f, getRoadmapEmbed } = setup();
    f.componentInstance.load();
    f.detectChanges();
    expect(getRoadmapEmbed).not.toHaveBeenCalled();
    expect(f.componentInstance.activeProject()).toBeNull();
    f.componentInstance.reloadForProjectSwitch();
    expect(getRoadmapEmbed).toHaveBeenCalledWith(1);
  });

  it('shows iframe when embed URL is set', () => {
    const { f } = setup();
    const iframe = f.nativeElement.querySelector('.roadmap-embed') as HTMLIFrameElement | null;
    expect(iframe).toBeTruthy();
    expect(iframe!.title).toBe('draw-my-map ロードマップ');
    f.destroy();
  });

  it('shows empty state when embed URL is null', () => {
    const { f } = setup({
      getRoadmapEmbed: vi.fn(() => of({ embedUrl: null })),
    });
    expect(f.nativeElement.textContent).toContain('ロードマップはまだ設定されていません');
    expect(f.nativeElement.querySelector('.roadmap-embed')).toBeFalsy();
    expect(f.nativeElement.querySelector('.embed-form')).toBeTruthy();
    f.destroy();
  });

  it('hides iframe when API returns a disallowed host', () => {
    const { f } = setup({
      getRoadmapEmbed: vi.fn(() => of({ embedUrl: 'https://evil.example/share/hijack' })),
    });
    expect(f.componentInstance.embedUrl()).toBeNull();
    expect(f.nativeElement.querySelector('.roadmap-embed')).toBeFalsy();
    expect(f.nativeElement.textContent).toContain('ロードマップはまだ設定されていません');
    f.destroy();
  });

  it('hides embed form for guests', () => {
    const { f, getRoadmapEmbed } = setup(
      { getRoadmapEmbed: vi.fn(() => of({ embedUrl: null })) },
      { user: () => null, isAdmin: () => false },
    );
    expect(getRoadmapEmbed).not.toHaveBeenCalled();
    expect(f.nativeElement.querySelector('.embed-form')).toBeFalsy();
    f.destroy();
  });

  it('reloads embed when project switches', () => {
    const { f, session, getRoadmapEmbed } = setup();
    getRoadmapEmbed.mockReturnValueOnce(of({ embedUrl: 'https://draw-my-map.example/share/other' }));
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    expect(getRoadmapEmbed).toHaveBeenCalledTimes(2);
    expect(f.componentInstance.embedUrl()).toBe('https://draw-my-map.example/share/other');
    f.destroy();
  });

  it('drops stale embed response after a newer load generation', () => {
    const held = new Subject<{ embedUrl: string | null }>();
    const getRoadmapEmbed = vi
      .fn()
      .mockReturnValueOnce(of({ embedUrl: 'https://draw-my-map.example/share/v1' }))
      .mockReturnValueOnce(held.asObservable())
      .mockReturnValueOnce(of({ embedUrl: 'https://draw-my-map.example/share/v2' }));
    TestBed.configureTestingModule({
      imports: [Roadmap],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            getRoadmapEmbed,
            patchProject: vi.fn(),
            downloadRoadmapExport: vi.fn(),
          },
        },
        {
          provide: AuthSession,
          useValue: { user: () => ({ id: 1, role: 'admin' }), isAdmin: () => true },
        },
        {
          provide: ActivatedRoute,
          useValue: { queryParamMap: of(convertToParamMap({})) },
        },
      ],
    });
    const f = TestBed.createComponent(Roadmap);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    f.detectChanges();
    expect(f.componentInstance.embedUrl()).toBe('https://draw-my-map.example/share/v1');

    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.componentInstance.load();
    held.next({ embedUrl: 'https://draw-my-map.example/share/stale' });
    held.complete();
    f.detectChanges();
    expect(f.componentInstance.embedUrl()).toBe('https://draw-my-map.example/share/v2');
    f.destroy();
  });

  it('shows error instead of empty copy when GET fails', () => {
    const { f } = setup({
      getRoadmapEmbed: vi.fn(() => throwError(() => ({ status: 500 }))),
    });
    const text = f.nativeElement.textContent as string;
    expect(text).not.toContain('ロードマップはまだ設定されていません');
    expect(text).toMatch(/失敗|エラー|読み込み|通信/);
    f.destroy();
  });

  it('disables export while project is switching', () => {
    const { f, session } = setup();
    session.switching.set(true);
    f.detectChanges();
    const btn = [
      ...f.nativeElement.querySelectorAll('.heading-actions button'),
    ].find((el: Element) => (el.textContent ?? '').includes('draw-my-map')) as
      | HTMLButtonElement
      | undefined;
    expect(btn?.disabled).toBe(true);
    f.destroy();
  });

  it('allows export without embed URL', () => {
    const { f, downloadRoadmapExport } = setup({
      getRoadmapEmbed: vi.fn(() => of({ embedUrl: null })),
    });
    const exportBtn = [
      ...f.nativeElement.querySelectorAll('.heading-actions button'),
    ].find((el: Element) => (el.textContent ?? '').includes('draw-my-map')) as
      | HTMLButtonElement
      | undefined;
    expect(exportBtn?.disabled).toBe(false);
    const objectUrlSpy = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:test');
    exportBtn!.click();
    f.detectChanges();
    expect(downloadRoadmapExport).toHaveBeenCalledWith(1);
    expect(objectUrlSpy).toHaveBeenCalled();
    objectUrlSpy.mockRestore();
    f.destroy();
  });

  it('drops stale export after action generation advances', () => {
    const held = new Subject<HttpResponse<Blob>>();
    const downloadRoadmapExport = vi.fn().mockReturnValueOnce(held.asObservable());
    const objectUrlSpy = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:stale-test');
    const { f, session } = setup({ downloadRoadmapExport });
    const exportBtn = [
      ...f.nativeElement.querySelectorAll('.heading-actions button'),
    ].find((el: Element) => (el.textContent ?? '').includes('draw-my-map')) as
      | HTMLButtonElement
      | undefined;
    exportBtn!.click();
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    held.next(
      new HttpResponse({
        body: new Blob(['stale'], { type: 'application/json' }),
      }),
    );
    held.complete();
    f.detectChanges();
    expect(objectUrlSpy).not.toHaveBeenCalled();
    objectUrlSpy.mockRestore();
    f.destroy();
  });

  it('sets actionError when export fails', () => {
    const { f } = setup({
      downloadRoadmapExport: vi.fn(() => throwError(() => ({ status: 500 }))),
    });
    const exportBtn = [
      ...f.nativeElement.querySelectorAll('.heading-actions button'),
    ].find((el: Element) => (el.textContent ?? '').includes('draw-my-map')) as
      | HTMLButtonElement
      | undefined;
    exportBtn!.click();
    f.detectChanges();
    expect(f.componentInstance.actionError()).toMatch(/失敗|エラー|通信/);
    f.destroy();
  });

  it('saves embed URL via patchProject', () => {
    const { f, patchProject, getRoadmapEmbed } = setup({
      getRoadmapEmbed: vi
        .fn()
        .mockReturnValueOnce(of({ embedUrl: null }))
        .mockReturnValueOnce(of({ embedUrl: 'https://draw-my-map.example/share/new' })),
    });
    const input = f.nativeElement.querySelector('.embed-form input') as HTMLInputElement;
    input.value = 'https://draw-my-map.example/share/new';
    input.dispatchEvent(new Event('input'));
    f.detectChanges();
    const save = f.nativeElement.querySelector('.embed-form .primary') as HTMLButtonElement;
    save.click();
    f.detectChanges();
    expect(patchProject).toHaveBeenCalledWith(1, {
      drawMyMapEmbedUrl: 'https://draw-my-map.example/share/new',
    });
    expect(getRoadmapEmbed).toHaveBeenCalledTimes(2);
    f.destroy();
  });
});

describe('Router roadmap path', () => {
  it('requires the same login guard for shared roadmaps and tickets', async () => {
    const { routes } = await import('./app.routes');
    const { authGuard } = await import('./auth.guard');
    for (const path of ['roadmap', 'items/:number', 'items/:number/solution']) {
      expect(routes.find(r => r.path === path)?.canActivate).toContain(authGuard);
    }
  });
});