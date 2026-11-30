import { ActivatedRoute, provideRouter } from '@angular/router';
import { AuthSession } from './auth-session';
import { TestBed } from '@angular/core/testing';
import { HttpHeaders, HttpResponse } from '@angular/common/http';
import { of, Subject, throwError } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectSession } from './project-session';
import { RoadmapNode } from './models';
import { Roadmap, parseItemNumbers, sortRoadmapNodes } from './roadmap';

function node(
  partial: Partial<RoadmapNode> & Pick<RoadmapNode, 'id' | 'title'>,
): RoadmapNode {
  return {
    projectId: partial.projectId ?? 1,
    description: partial.description ?? '',
    position: partial.position ?? 0,
    canvasX: partial.canvasX ?? 0,
    canvasY: partial.canvasY ?? 0,
    parentId: partial.parentId ?? null,
    status: partial.status ?? 'incomplete',
    items: partial.items ?? [],
    createdAt: partial.createdAt ?? '',
    updatedAt: partial.updatedAt ?? '',
    verifiedAt: partial.verifiedAt ?? null,
    ...partial,
  };
}

describe('parseItemNumbers', () => {
  it('parses comma-separated unique positive integers', () => {
    expect(parseItemNumbers('1, 2, 2, 3')).toEqual([1, 2, 3]);
    expect(parseItemNumbers('')).toEqual([]);
  });

  it('rejects invalid tokens', () => {
    expect(parseItemNumbers('0')).toBeNull();
    expect(parseItemNumbers('abc')).toBeNull();
  });
});

describe('sortRoadmapNodes', () => {
  it('orders by position then id', () => {
    const rows = [
      node({ id: 2, title: 'b', position: 1 }),
      node({ id: 3, title: 'c', position: 0 }),
      node({ id: 1, title: 'a', position: 0 }),
    ];
    expect(sortRoadmapNodes(rows).map((n) => n.id)).toEqual([1, 3, 2]);
  });
});

describe('Roadmap page', () => {
  let restoreDialog: () => void;
  let confirmSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    const proto = HTMLDialogElement.prototype as HTMLDialogElement & {
      showModal?: () => void;
      close?: () => void;
    };
    const origShowModal = proto.showModal;
    const origClose = proto.close;
    proto.showModal = function () {
      this.open = true;
    };
    proto.close = function () {
      this.open = false;
    };
    restoreDialog = () => {
      proto.showModal = origShowModal;
      proto.close = origClose;
    };
    confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true);
  });

  afterEach(() => {
    restoreDialog();
    confirmSpy.mockRestore();
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function setup(apiOverrides: Record<string, unknown> = {}) {
    const api = {
      listRoadmapEdges: vi.fn(() => of({ edges: [] })),
      putRoadmapEdges: vi.fn(() => of({ edges: [] })),
      listRoadmapNodes: vi.fn(() =>
        of({
          nodes: [
            node({
              id: 1,
              title: '認証基盤',
              position: 0,
              status: 'incomplete',
            }),
            node({
              id: 2,
              title: '通知',
              position: 1,
              status: 'items_done',
              items: [{ number: 7, title: 'PBI-7', columnName: 'Done' }],
            }),
            node({
              id: 3,
              title: '完了済み',
              position: 2,
              status: 'verified',
              items: [{ number: 8, title: 'PBI-8', columnName: 'Done' }],
            }),
          ],
        }),
      ),
      createRoadmapNode: vi.fn(() => of(node({ id: 9, title: '新規', position: 3 }))),
      patchRoadmapNode: vi.fn((_p: number, id: number, patch: { position?: number }) =>
        of(node({ id, title: 'x', position: patch.position ?? 0 })),
      ),
      deleteRoadmapNode: vi.fn(() => of(undefined)),
      putRoadmapNodeItems: vi.fn((_p: number, id: number) =>
        of(node({ id, title: 'x', position: 0, items: [] })),
      ),
      verifyRoadmapNode: vi.fn((_p: number, id: number) =>
        of(node({ id, title: '通知', position: 1, status: 'verified', items: [] })),
      ),
      clearRoadmapNodeVerify: vi.fn(),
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
          },
        },
        {
          provide: ActivatedRoute,
          useValue: { snapshot: { queryParamMap: { get: () => null as string | null } } },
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
      listRoadmapNodes: api.listRoadmapNodes as ReturnType<typeof vi.fn>,
      verifyRoadmapNode: api.verifyRoadmapNode as ReturnType<typeof vi.fn>,
    };
  }

  it('shows status labels for each node', () => {
    const { f } = setup();
    const text = f.nativeElement.textContent as string;
    expect(text).toContain('未完了');
    expect(text).toContain('PBI完了');
    expect(text).toContain('動作確認済み');
    f.destroy();
  });

  it('disables verify unless status is items_done', () => {
    const { f } = setup();
    const buttons = [
      ...f.nativeElement.querySelectorAll('.roadmap-row .roadmap-actions .primary'),
    ] as HTMLButtonElement[];
    expect(buttons.length).toBe(3);
    expect(buttons[0].disabled).toBe(true);
    expect(buttons[1].disabled).toBe(false);
    expect(buttons[2].disabled).toBe(true);
    f.destroy();
  });

  it('reloads when project switches', () => {
    const { f, session, listRoadmapNodes } = setup();
    listRoadmapNodes.mockReturnValueOnce(
      of({ nodes: [node({ id: 10, title: '別プロジェクト', projectId: 2 })] }),
    );
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.detectChanges();
    expect(listRoadmapNodes).toHaveBeenCalledTimes(2);
    expect(f.nativeElement.textContent).toContain('別プロジェクト');
    f.destroy();
  });

  it('drops stale list response after a newer load generation', () => {
    const held = new Subject<{ nodes: RoadmapNode[] }>();
    const listRoadmapNodes = vi
      .fn()
      .mockReturnValueOnce(
        of({ nodes: [node({ id: 1, title: '初期', position: 0 })] }),
      )
      .mockReturnValueOnce(held.asObservable())
      .mockReturnValueOnce(
        of({ nodes: [node({ id: 2, title: '最新', position: 0 })] }),
      );
    TestBed.configureTestingModule({
      imports: [Roadmap],
      providers: [
        provideRouter([]),
        {
          provide: Api,
          useValue: {
            listRoadmapNodes,
            createRoadmapNode: vi.fn(),
            patchRoadmapNode: vi.fn(),
            deleteRoadmapNode: vi.fn(),
            putRoadmapNodeItems: vi.fn(),
            verifyRoadmapNode: vi.fn(),
            clearRoadmapNodeVerify: vi.fn(),
            listRoadmapEdges: vi.fn(() => of({ edges: [] })),
            putRoadmapEdges: vi.fn(() => of({ edges: [] })),
            downloadRoadmapExport: vi.fn(),
          },
        },
      ],
    });
    const f = TestBed.createComponent(Roadmap);
    const session = TestBed.inject(ProjectSession);
    session.activeId.set(1);
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('初期');

    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    f.componentInstance.load();
    held.next({ nodes: [node({ id: 99, title: '遅延', position: 0 })] });
    held.complete();
    f.detectChanges();
    expect(f.nativeElement.textContent).toContain('最新');
    expect(f.nativeElement.textContent).not.toContain('遅延');
    f.destroy();
  });

  it('calls verify API only for items_done row', () => {
    const { f, verifyRoadmapNode } = setup();
    const rows = f.nativeElement.querySelectorAll('.roadmap-row');
    const verifyBtn = rows[1].querySelector('.primary') as HTMLButtonElement;
    verifyBtn.click();
    f.detectChanges();
    expect(verifyRoadmapNode).toHaveBeenCalledWith(1, 2);
    f.destroy();
  });

  it('shows error instead of empty copy when GET fails', () => {
    const { f } = setup({
      listRoadmapNodes: vi.fn(() => throwError(() => ({ status: 500 }))),
    });
    const text = f.nativeElement.textContent as string;
    expect(text).not.toContain('ロードマップノードはまだありません');
    expect(text).toMatch(/失敗|エラー|読み込み|通信/);
    f.destroy();
  });

  it('reloads list when second reorder patch fails', () => {
    const listRoadmapNodes = vi
      .fn()
      .mockReturnValueOnce(
        of({
          nodes: [
            node({ id: 1, title: 'A', position: 0 }),
            node({ id: 2, title: 'B', position: 1 }),
          ],
        }),
      )
      .mockReturnValueOnce(
        of({
          nodes: [
            node({ id: 1, title: 'A-synced', position: 0 }),
            node({ id: 2, title: 'B-synced', position: 1 }),
          ],
        }),
      );
    const patchRoadmapNode = vi
      .fn()
      .mockReturnValueOnce(of(node({ id: 1, title: 'A', position: 1 })))
      .mockReturnValueOnce(throwError(() => ({ status: 500, message: 'fail' })));
    const { f } = setup({ listRoadmapNodes, patchRoadmapNode });
    const down = f.nativeElement.querySelector(
      '.roadmap-row:first-child button[aria-label="下へ"]',
    ) as HTMLButtonElement | null;
    const buttons = [
      ...f.nativeElement.querySelectorAll('.roadmap-row:first-child .roadmap-actions button'),
    ] as HTMLButtonElement[];
    const moveDown =
      down ??
      buttons.find((b) => (b.textContent ?? '').includes('下') || b.getAttribute('title') === '下へ');
    expect(moveDown).toBeTruthy();
    moveDown!.click();
    f.detectChanges();
    expect(patchRoadmapNode).toHaveBeenCalledTimes(2);
    expect(listRoadmapNodes).toHaveBeenCalledTimes(2);
    expect(f.nativeElement.textContent).toContain('A-synced');
    f.destroy();
  });

  it('toggles list and canvas views', () => {
    const { f } = setup();
    expect(f.nativeElement.querySelector('.roadmap-list')).toBeTruthy();
    f.componentInstance.setViewMode('canvas');
    f.detectChanges();
    expect(f.nativeElement.querySelector('.roadmap-canvas')).toBeTruthy();
    expect(f.nativeElement.querySelector('.roadmap-list')).toBeFalsy();
    f.destroy();
  });

  it('debounces canvas position patch after drag', async () => {
    vi.useFakeTimers();
    const patchRoadmapNode = vi.fn(() => of(node({ id: 1, title: 'A', canvasX: 120, canvasY: 80 })));
    const { f } = setup({ patchRoadmapNode });
    f.componentInstance.setViewMode('canvas');
    f.detectChanges();
    const n = node({ id: 1, title: 'A', canvasX: 0, canvasY: 0 });
    f.componentInstance.onNodeDragStart(n, { clientX: 10, clientY: 10, stopPropagation: () => {} } as PointerEvent);
    f.componentInstance.onCanvasPanMove({ clientX: 130, clientY: 90 } as PointerEvent);
    f.componentInstance.onCanvasPanEnd();
    expect(patchRoadmapNode).not.toHaveBeenCalled();
    vi.advanceTimersByTime(300);
    expect(patchRoadmapNode).toHaveBeenCalledWith(1, 1, { canvasX: 120, canvasY: 80 });
    vi.useRealTimers();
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

  it('drops stale export after action generation advances', () => {
    const held = new Subject<HttpResponse<Blob>>();
    const downloadRoadmapExport = vi
      .fn()
      .mockReturnValueOnce(held.asObservable());
    const objectUrlSpy = vi
      .spyOn(URL, 'createObjectURL')
      .mockReturnValue('blob:stale-test');
    const { f, session } = setup({ downloadRoadmapExport });
    const exportBtn = [
      ...f.nativeElement.querySelectorAll('.heading-actions button'),
    ].find((el: Element) => (el.textContent ?? '').includes('draw-my-map')) as
      | HTMLButtonElement
      | undefined;
    expect(exportBtn).toBeTruthy();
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

  it('drops stale position patch after project switch generation bump', async () => {
    vi.useFakeTimers();
    const patchRoadmapNode = vi.fn(() => of(node({ id: 1, title: 'A', canvasX: 50, canvasY: 50 })));
    const { f, session } = setup({ patchRoadmapNode });
    f.componentInstance.setViewMode('canvas');
    f.detectChanges();
    const n = node({ id: 1, title: 'A' });
    f.componentInstance.onNodeDragStart(n, { clientX: 0, clientY: 0, stopPropagation: () => {} } as PointerEvent);
    f.componentInstance.onCanvasPanMove({ clientX: 50, clientY: 50 } as PointerEvent);
    f.componentInstance.onCanvasPanEnd();
    session.switching.set(true);
    f.componentInstance.reloadForProjectSwitch();
    vi.advanceTimersByTime(300);
    expect(patchRoadmapNode).not.toHaveBeenCalled();
    vi.useRealTimers();
    f.destroy();
  });
});

describe('Router roadmap path', () => {
  it('has /roadmap with roadmapGuard', async () => {
    const { routes } = await import('./app.routes');
    const roadmap = routes.find((r) => r.path === 'roadmap');
    expect(roadmap?.canActivate).toBeTruthy();
  });
});