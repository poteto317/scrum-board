import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { LabelsSession } from './labels-session';
import { ListFilterBar, statusPillTone } from './list-filter-bar';
import { ListFilterSession } from './list-filter-session';
import { ProjectSession } from './project-session';
import { stubDialog } from './test/dialog-stub';

describe('ListFilterBar', () => {
  let http: HttpTestingController;
  let filterSession: ListFilterSession;
  let labelsSession: LabelsSession;
  let restoreDialog: () => void;

  beforeEach(() => {
    restoreDialog = stubDialog();
    vi.useFakeTimers();
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    http = TestBed.inject(HttpTestingController);
    TestBed.inject(ProjectSession).activeId.set(1);
    filterSession = TestBed.inject(ListFilterSession);
    labelsSession = TestBed.inject(LabelsSession);
    labelsSession.use(1);
    TestBed.inject(HttpTestingController)
      .expectOne('/api/labels?projectId=1')
      .flush({ labels: [] });
  });

  afterEach(() => {
    http.verify();
    TestBed.resetTestingModule();
    vi.useRealTimers();
    restoreDialog();
  });

  it.each(['board', 'backlog'] as const)('toggles status pill buttons on the %s', (view) => {
    const fx = TestBed.createComponent(ListFilterBar);
    fx.componentRef.setInput('view', view);
    fx.componentRef.setInput('columns', [
      { id: 1, name: 'Todo', position: 0 },
      { id: 2, name: 'Doing', position: 1 },
      { id: 3, name: 'Review', position: 2 },
      { id: 4, name: 'Done', position: 3 },
    ]);
    fx.detectChanges();
    const pills = Array.from<HTMLButtonElement>(
      fx.nativeElement.querySelectorAll('button.list-filter-status'),
    );
    expect(pills.map((p) => p.getAttribute('data-status'))).toEqual([
      'default',
      'doing',
      'review',
      'done',
    ]);
    const pressed = () => pills.map((p) => p.getAttribute('aria-pressed') === 'true');
    const active = () => pills.map((p) => p.classList.contains('active'));
    const click = (el: HTMLElement) => {
      el.click();
      fx.detectChanges();
      return [pressed(), filterSession.filter(view).statusIds];
    };
    const clear = Array.from<HTMLButtonElement>(fx.nativeElement.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'クリア',
    )!;

    expect(pressed()).toEqual([true, true, true, true]);
    expect(active()).toEqual([true, true, true, true]);
    expect(click(pills[1])).toEqual([[true, false, true, true], [1, 3, 4]]);
    expect(active()).toEqual([true, false, true, true]);
    expect(click(pills[1])).toEqual([[true, true, true, true], []]);
    click(pills[0]);
    click(pills[1]);
    expect(click(pills[2])).toEqual([[false, false, false, true], [4]]);
    // The last one: nothing would be left to show, so everything is shown again.
    expect(click(pills[3])).toEqual([[true, true, true, true], []]);
    expect(active()).toEqual([true, true, true, true]);
    click(pills[0]);
    expect(click(clear)).toEqual([[true, true, true, true], []]);
    expect(active()).toEqual([true, true, true, true]);
    fx.destroy();
  });

  it('maps column names to statusPillTone with default fallback', () => {
    expect(statusPillTone('Doing')).toBe('doing');
    expect(statusPillTone('Review')).toBe('review');
    expect(statusPillTone('Done')).toBe('done');
    expect(statusPillTone('Todo')).toBe('default');
    expect(statusPillTone('Close')).toBe('default');
    expect(statusPillTone('doing')).toBe('default');
    expect(statusPillTone('custom')).toBe('default');
  });

  it('toggles label pills, clears query/status/labels, and emits managingLabelsChange', async () => {
    labelsSession.labels.set([
      { id: 10, name: 'Bug', color: '#ef4444' },
      { id: 20, name: 'API', color: '#3b82f6' },
    ]);
    labelsSession.loaded.set(true);
    filterSession.load();
    http.expectOne('/api/list-filter?projectId=1').flush({
      board: { query: '', statusIds: [], labelIds: [] },
      backlog: { query: '', statusIds: [], labelIds: [] },
    });

    const fx = TestBed.createComponent(ListFilterBar);
    fx.componentRef.setInput('view', 'board');
    fx.componentRef.setInput('columns', [
      { id: 1, name: 'Todo', position: 0 },
      { id: 2, name: 'Doing', position: 1 },
    ]);
    const openedEvents: boolean[] = [];
    fx.componentInstance.managingLabelsChange.subscribe((v) => openedEvents.push(v));
    fx.detectChanges();

    const pills = Array.from<HTMLButtonElement>(
      fx.nativeElement.querySelectorAll('.list-filter-label-pill'),
    );
    expect(pills).toHaveLength(2);
    pills[0].click();
    fx.detectChanges();
    expect(filterSession.filter('board').labelIds).toEqual([10]);
    expect(pills[0].getAttribute('aria-pressed')).toBe('true');

    // Type query and toggle status pill, then click clear button.
    const search = fx.nativeElement.querySelector('input[type="search"]') as HTMLInputElement;
    search.value = 'login';
    search.dispatchEvent(new Event('input'));
    const statusPill = fx.nativeElement.querySelector('button.list-filter-status') as HTMLButtonElement;
    statusPill.click();
    fx.detectChanges();
    expect(filterSession.filter('board')).toEqual({
      query: 'login',
      statusIds: [2],
      labelIds: [10],
    });

    const clearBtn = Array.from<HTMLButtonElement>(fx.nativeElement.querySelectorAll('button')).find(
      (b) => b.textContent?.trim() === 'クリア',
    );
    expect(clearBtn).toBeTruthy();
    const manageBtn = fx.nativeElement.querySelector('.list-filter-manage-btn') as HTMLButtonElement;
    expect(clearBtn!.compareDocumentPosition(manageBtn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    clearBtn!.click();
    fx.detectChanges();
    expect(filterSession.filter('board')).toEqual({
      query: '',
      statusIds: [],
      labelIds: [],
    });

    await vi.advanceTimersByTimeAsync(300);
    const putReq = http.expectOne('/api/list-filter?projectId=1');
    putReq.flush(putReq.request.body);

    // Manage button opens LabelManagerDialog (which triggers /api/labels load) and emits true.
    manageBtn.click();
    fx.detectChanges();
    http.expectOne('/api/labels?projectId=1').flush({ labels: labelsSession.labels() });
    expect(openedEvents).toEqual([true]);

    fx.componentInstance.setManagingLabels(false);
    fx.detectChanges();
    expect(openedEvents).toEqual([true, false]);
    fx.destroy();
  });
});
