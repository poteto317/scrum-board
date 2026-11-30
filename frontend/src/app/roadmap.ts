import { ActiveProjectContext } from './active-project-context';
import {
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AuthSession } from './auth-session';
import { Subscription, finalize, forkJoin, map, mergeMap, of } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { textLimit } from './form-validation';
import { formatItemNumber } from './item-number';
import { Modal } from './modal';
import {
  ROADMAP_NODE_DESCRIPTION_MAX,
  ROADMAP_NODE_TITLE_MAX,
  RoadmapNode,
  RoadmapNodeEdge,
  RoadmapNodeStatus,
  RoadmapEdit,
  RoadmapView,
  roadmapStatusLabel,
} from './models';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

@Component({
  selector: 'app-roadmap',
  imports: [RouterLink, ReactiveFormsModule, Modal, ActiveProjectContext],
  templateUrl: './roadmap.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './roadmap.css',
})
export class Roadmap implements OnInit {
  readonly formatItemNumber = formatItemNumber;
  readonly statusLabel = roadmapStatusLabel;

  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly auth = inject(AuthSession);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);

  /** Set when opened via /roadmap?project= without login. */
  readonly guestProjectId = signal<number | null>(null);
  readonly isGuestViewer = computed(() => this.auth.user() == null);
  readonly activeProject = computed(() => {
    const id = this.projectId();
    if (id == null) return null;
    return this.projectSession.projects().find((p) => p.id === id) ?? null;
  });
  readonly canEditRoadmap = computed(() => {
    if (this.isGuestViewer()) return false;
    const p = this.activeProject();
    if (!p) return false;
    if (p.roadmapEdit === 'admins') return this.auth.isAdmin();
    return true;
  });
  /** ボード全体の管理者（プロジェクト別ロールではない） */
  readonly isBoardAdmin = computed(() => this.auth.isAdmin());
  readonly settingsSaving = signal(false);
  readonly settingsError = signal('');

  readonly projectSwitching = computed(() =>
    this.guestProjectId() != null ? false : this.projectSession.switching(),
  );
  private loadGeneration = 0;
  private actionGeneration = 0;
  private projectSwitchSub?: Subscription;
  private positionPatchTimer?: ReturnType<typeof setTimeout>;
  private dragNodeId: number | null = null;
  private dragOriginX = 0;
  private dragOriginY = 0;
  private dragStartCanvasX = 0;
  private dragStartCanvasY = 0;
  private panning = false;
  private panStartClientX = 0;
  private panStartClientY = 0;
  private panOriginX = 0;
  private panOriginY = 0;

  readonly viewMode = signal<'list' | 'canvas'>('list');
  readonly edges = signal<RoadmapNodeEdge[]>([]);
  readonly panX = signal(0);
  readonly panY = signal(0);
  readonly edgeLinkFrom = signal<number | null>(null);
  readonly linkingEdges = signal(false);
  readonly canvasBusy = signal(false);

  readonly nodes = signal<RoadmapNode[]>([]);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly exporting = signal(false);
  readonly busyNodeId = signal<number | null>(null);

  readonly editorOpen = signal(false);
  readonly editorSaving = signal(false);
  readonly editorError = signal('');
  /** null = create mode */
  readonly editingId = signal<number | null>(null);

  readonly editorForm = new FormGroup({
    title: new FormControl('', {
      nonNullable: true,
      validators: [textLimit(ROADMAP_NODE_TITLE_MAX, true)],
    }),
    description: new FormControl('', {
      nonNullable: true,
      validators: [textLimit(ROADMAP_NODE_DESCRIPTION_MAX, false)],
    }),
    itemNumbers: new FormControl('', { nonNullable: true }),
    parentId: new FormControl<string>('', { nonNullable: true }),
  });

  ngOnInit() {
    const raw = this.route.snapshot.queryParamMap.get('project');
    if (raw != null) {
      const n = Number(raw);
      if (Number.isInteger(n) && n > 0) {
        if (this.auth.user() == null) {
          this.guestProjectId.set(n);
        } else {
          this.projectSession.viewFromDeepLink(n);
        }
      }
    }
    this.load();
    if (this.guestProjectId() == null) {
      bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
        this.reloadForProjectSwitch(),
      );
    }
    this.destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.clearPositionPatchTimer();
      this.loadGeneration++;
      this.actionGeneration++;
    });
  }

  setViewMode(mode: 'list' | 'canvas') {
    this.viewMode.set(mode);
    this.cancelEdgeLinking();
  }

  parentTitle(node: RoadmapNode): string | null {
    if (node.parentId == null) return null;
    const parent = this.nodes().find((n) => n.id === node.parentId);
    return parent?.title ?? null;
  }

  parentOptions(editingId: number | null): RoadmapNode[] {
    return this.nodes().filter((n) => n.id !== editingId && n.parentId == null);
  }

  toggleEdgeLinking() {
    if (this.linkingEdges()) {
      this.cancelEdgeLinking();
      return;
    }
    this.linkingEdges.set(true);
    this.edgeLinkFrom.set(null);
  }

  cancelEdgeLinking() {
    this.linkingEdges.set(false);
    this.edgeLinkFrom.set(null);
  }

  onCanvasNodeClick(node: RoadmapNode, event: MouseEvent) {
    if (this.dragNodeId != null) return;
    if (!this.canEditRoadmap()) return;
    if (!this.linkingEdges()) return;
    event.stopPropagation();
    const from = this.edgeLinkFrom();
    if (from == null) {
      this.edgeLinkFrom.set(node.id);
      return;
    }
    if (from === node.id) return;
    const projectId = this.projectId();
    if (projectId == null) return;
    const exists = this.edges().some((e) => e.fromNodeId === from && e.toNodeId === node.id);
    if (exists) {
      this.cancelEdgeLinking();
      return;
    }
    const next = [
      ...this.edges().map((e) => ({ fromNodeId: e.fromNodeId, toNodeId: e.toNodeId })),
      { fromNodeId: from, toNodeId: node.id },
    ];
    const generation = ++this.actionGeneration;
    this.canvasBusy.set(true);
    this.api.putRoadmapEdges(projectId, next).subscribe({
      next: (res) => {
        if (generation !== this.actionGeneration) return;
        this.edges.set(res.edges ?? []);
        this.cancelEdgeLinking();
        this.canvasBusy.set(false);
      },
      error: (err) => {
        if (generation !== this.actionGeneration) return;
        this.actionError.set(errorMessage(err));
        this.canvasBusy.set(false);
      },
    });
  }

  onCanvasPanStart(event: PointerEvent) {
    if ((event.target as HTMLElement).closest('.canvas-node')) return;
    this.panning = true;
    this.panStartClientX = event.clientX;
    this.panStartClientY = event.clientY;
    this.panOriginX = this.panX();
    this.panOriginY = this.panY();
  }

  onCanvasPanMove(event: PointerEvent) {
    if (this.dragNodeId != null) {
      const dx = event.clientX - this.dragOriginX;
      const dy = event.clientY - this.dragOriginY;
      const id = this.dragNodeId;
      this.nodes.update((rows) =>
        rows.map((n) =>
          n.id === id
            ? {
                ...n,
                canvasX: this.dragStartCanvasX + dx,
                canvasY: this.dragStartCanvasY + dy,
              }
            : n,
        ),
      );
      return;
    }
    if (!this.panning) return;
    const dx = event.clientX - this.panStartClientX;
    const dy = event.clientY - this.panStartClientY;
    this.panX.set(this.panOriginX + dx);
    this.panY.set(this.panOriginY + dy);
  }

  onCanvasPanEnd() {
    if (this.dragNodeId != null) {
      const id = this.dragNodeId;
      this.dragNodeId = null;
      const node = this.nodes().find((n) => n.id === id);
      if (node) this.schedulePositionPatch(node);
    }
    this.panning = false;
  }

  onNodeDragStart(node: RoadmapNode, event: PointerEvent) {
    if (!this.canEditRoadmap() || this.linkingEdges() || this.projectSwitching()) return;
    event.stopPropagation();
    (event.currentTarget as HTMLElement | null)?.setPointerCapture?.(event.pointerId);
    this.dragNodeId = node.id;
    this.dragOriginX = event.clientX;
    this.dragOriginY = event.clientY;
    this.dragStartCanvasX = node.canvasX ?? defaultCanvasX(node);
    this.dragStartCanvasY = node.canvasY ?? defaultCanvasY(node);
  }

  nodeCanvasLeft(node: RoadmapNode): number {
    return (node.canvasX ?? defaultCanvasX(node)) + this.panX();
  }

  nodeCanvasTop(node: RoadmapNode): number {
    return (node.canvasY ?? defaultCanvasY(node)) + this.panY();
  }

  nodeById(id: number): RoadmapNode | undefined {
    return this.nodes().find((n) => n.id === id);
  }

  edgePath(from: RoadmapNode, to: RoadmapNode): string {
    const x1 = this.nodeCanvasLeft(from) + CANVAS_NODE_W / 2;
    const y1 = this.nodeCanvasTop(from) + CANVAS_NODE_H / 2;
    const x2 = this.nodeCanvasLeft(to) + CANVAS_NODE_W / 2;
    const y2 = this.nodeCanvasTop(to) + CANVAS_NODE_H / 2;
    return `M ${x1} ${y1} L ${x2} ${y2}`;
  }

  private clearPositionPatchTimer() {
    if (this.positionPatchTimer != null) {
      clearTimeout(this.positionPatchTimer);
      this.positionPatchTimer = undefined;
    }
  }

  private schedulePositionPatch(node: RoadmapNode) {
    this.clearPositionPatchTimer();
    const projectId = this.projectId();
    if (projectId == null) return;
    const generation = this.actionGeneration;
    const canvasX = node.canvasX ?? defaultCanvasX(node);
    const canvasY = node.canvasY ?? defaultCanvasY(node);
    this.positionPatchTimer = setTimeout(() => {
      if (generation !== this.actionGeneration) return;
      this.api.patchRoadmapNode(projectId, node.id, { canvasX, canvasY }).subscribe({
        next: (updated) => {
          if (generation !== this.actionGeneration) return;
          this.upsertNode(updated);
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
    }, 300);
  }

  load() {
    this.fetchNodes(false);
  }

  exportDrawMyMap() {
    const projectId = this.projectId();
    if (
      projectId == null ||
      this.exporting() ||
      this.projectSwitching() ||
      this.loading() ||
      !!this.error() ||
      this.nodes().length === 0
    ) {
      return;
    }
    const generation = ++this.actionGeneration;
    this.exporting.set(true);
    this.actionError.set('');
    this.api
      .downloadRoadmapExport(projectId)
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.exporting.set(false);
        }),
      )
      .subscribe({
        next: (res) => {
          if (generation !== this.actionGeneration) return;
          const blob = res.body;
          if (!blob) {
            this.actionError.set('書き出しに失敗しました。');
            return;
          }
          const name =
            roadmapExportFilenameFromDisposition(res.headers.get('Content-Disposition')) ??
            defaultRoadmapExportFilename(projectId);
          const url = URL.createObjectURL(blob);
          const anchor = document.createElement('a');
          anchor.href = url;
          anchor.download = name;
          anchor.rel = 'noopener';
          anchor.click();
          URL.revokeObjectURL(url);
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }

  /** @internal project-switch reload with stale-response protection. */
  reloadForProjectSwitch() {
    this.fetchNodes(true);
  }

  shareUrl(): string {
    const id = this.projectId();
    if (id == null) return '';
    if (typeof window === 'undefined') return `/roadmap?project=${id}`;
    return `${window.location.origin}/roadmap?project=${id}`;
  }

  patchRoadmapAccess(field: 'roadmapView' | 'roadmapEdit', value: string) {
    if (!this.isBoardAdmin() || this.settingsSaving()) return;
    const project = this.activeProject();
    const projectId = this.projectId();
    if (project == null || projectId == null) return;
    const body =
      field === 'roadmapView'
        ? { roadmapView: value as RoadmapView }
        : { roadmapEdit: value as RoadmapEdit };
    this.settingsSaving.set(true);
    this.settingsError.set('');
    this.api.patchProject(projectId, body).subscribe({
      next: (updated) => {
        this.projectSession.projects.update((list) =>
          list.map((p) => (p.id === updated.id ? updated : p)),
        );
        this.settingsSaving.set(false);
      },
      error: (err) => {
        this.settingsError.set(errorMessage(err));
        this.settingsSaving.set(false);
      },
    });
  }

  private projectId(): number | null {
    const guest = this.guestProjectId();
    if (guest != null) return guest;
    const id = this.projectSession.activeId();
    return id != null && id > 0 ? id : null;
  }

  private fetchNodes(projectSwitch: boolean) {
    const projectId = this.projectId();
    if (projectId == null) {
      this.nodes.set([]);
      this.loading.set(false);
      this.error.set('');
      this.projectSession.endSwitch();
      return;
    }
    if (projectSwitch) {
      this.projectSwitchSub?.unsubscribe();
    }
    const generation = ++this.loadGeneration;
    if (projectSwitch) {
      ++this.actionGeneration;
      this.clearPositionPatchTimer();
      this.cancelEdgeLinking();
      this.closeEditor();
      this.busyNodeId.set(null);
      this.exporting.set(false);
      this.actionError.set('');
    }
    this.loading.set(true);
    this.error.set('');
    const req = forkJoin({
      nodes: this.api.listRoadmapNodes(projectId),
      edges: this.api.listRoadmapEdges(projectId),
    }).pipe(
      finalize(() => {
        if (generation === this.loadGeneration) this.loading.set(false);
      }),
    );
    const sub = req.subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        this.nodes.set(sortRoadmapNodes(res.nodes.nodes ?? []));
        this.edges.set(res.edges.edges ?? []);
        this.error.set('');
        this.projectSession.endSwitch();
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.nodes.set([]);
        this.edges.set([]);
        this.error.set(errorMessage(err));
        this.projectSession.endSwitch();
      },
    });
    if (projectSwitch) {
      this.projectSwitchSub = sub;
    }
  }

  openCreate() {
    if (
      !this.canEditRoadmap() ||
      this.loading() ||
      this.editorSaving() ||
      this.projectSwitching()
    ) {
      return;
    }
    this.editingId.set(null);
    this.editorForm.reset({ title: '', description: '', itemNumbers: '', parentId: '' });
    this.editorError.set('');
    this.editorOpen.set(true);
  }

  openEdit(node: RoadmapNode) {
    if (
      !this.canEditRoadmap() ||
      this.busyNodeId() !== null ||
      this.editorSaving() ||
      this.projectSwitching()
    ) {
      return;
    }
    this.editingId.set(node.id);
    const numbers = node.items.map((i) => String(i.number)).join(', ');
    this.editorForm.reset({
      title: node.title,
      description: node.description ?? '',
      itemNumbers: numbers,
      parentId: node.parentId != null ? String(node.parentId) : '',
    });
    this.editorError.set('');
    this.editorOpen.set(true);
  }

  closeEditor() {
    if (this.editorSaving()) return;
    this.editorOpen.set(false);
    this.editorError.set('');
    this.editingId.set(null);
  }

  submitEditor() {
    const projectId = this.projectId();
    if (projectId == null || this.editorSaving() || this.projectSwitching()) return;
    if (this.editorForm.invalid) {
      this.editorForm.markAllAsTouched();
      return;
    }
    const { title, description, itemNumbers, parentId } = this.editorForm.getRawValue();
    const trimmed = title.trim();
    if (!trimmed) {
      this.editorForm.markAllAsTouched();
      return;
    }
    const numbers = parseItemNumbers(itemNumbers);
    if (numbers === null) {
      this.editorError.set('PBI 番号はカンマ区切りの正の整数で入力してください。');
      return;
    }
    const parentPatch = parseParentId(parentId);
    if (parentPatch === undefined) {
      this.editorError.set('親ノードを確認してください。');
      return;
    }
    const generation = ++this.actionGeneration;
    this.editorSaving.set(true);
    this.editorError.set('');
    const finish = (node: RoadmapNode) => {
      if (generation !== this.actionGeneration) return;
      this.upsertNode(node);
      this.closeEditor();
    };
    const applyParent = (node: RoadmapNode) =>
      this.api
        .patchRoadmapNode(projectId, node.id, { parentId: parentPatch })
        .pipe(map((withParent) => ({ ...node, ...withParent })));
    const save$ =
      this.editingId() == null
        ? this.api.createRoadmapNode(projectId, { title: trimmed, description }).pipe(
            mergeMap((created) =>
              numbers.length === 0
                ? of(created)
                : this.api
                    .putRoadmapNodeItems(projectId, created.id, numbers)
                    .pipe(map((withItems) => ({ ...created, ...withItems }))),
            ),
            mergeMap((created) => applyParent(created)),
          )
        : this.api
            .patchRoadmapNode(projectId, this.editingId()!, {
              title: trimmed,
              description,
            })
            .pipe(
              mergeMap((patched) =>
                this.api
                  .putRoadmapNodeItems(projectId, patched.id, numbers)
                  .pipe(map((withItems) => ({ ...patched, ...withItems }))),
              ),
              mergeMap((patched) => applyParent(patched)),
            );
    save$
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.editorSaving.set(false);
        }),
      )
      .subscribe({
        next: (node) => finish(node),
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.editorError.set(errorMessage(err));
          this.load();
        },
      });
  }

  deleteNode(node: RoadmapNode) {
    const projectId = this.projectId();
    if (
      projectId == null ||
      this.busyNodeId() !== null ||
      this.projectSwitching() ||
      !window.confirm(`「${node.title}」を削除しますか？`)
    ) {
      return;
    }
    const generation = ++this.actionGeneration;
    this.busyNodeId.set(node.id);
    this.actionError.set('');
    this.api
      .deleteRoadmapNode(projectId, node.id)
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.busyNodeId.set(null);
        }),
      )
      .subscribe({
        next: () => {
          if (generation !== this.actionGeneration) return;
          this.nodes.update((rows) => rows.filter((r) => r.id !== node.id));
          this.edges.update((rows) =>
            rows.filter((e) => e.fromNodeId !== node.id && e.toNodeId !== node.id),
          );
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }

  canVerify(status: RoadmapNodeStatus): boolean {
    return status === 'items_done';
  }

  verify(node: RoadmapNode) {
    const projectId = this.projectId();
    if (projectId == null || !this.canVerify(node.status) || this.busyNodeId() !== null) return;
    const generation = ++this.actionGeneration;
    this.busyNodeId.set(node.id);
    this.actionError.set('');
    this.api
      .verifyRoadmapNode(projectId, node.id)
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.busyNodeId.set(null);
        }),
      )
      .subscribe({
        next: (updated) => {
          if (generation !== this.actionGeneration) return;
          this.upsertNode(updated);
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }

  clearVerify(node: RoadmapNode) {
    const projectId = this.projectId();
    if (projectId == null || node.status !== 'verified' || this.busyNodeId() !== null) return;
    const generation = ++this.actionGeneration;
    this.busyNodeId.set(node.id);
    this.actionError.set('');
    this.api
      .clearRoadmapNodeVerify(projectId, node.id)
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.busyNodeId.set(null);
        }),
      )
      .subscribe({
        next: (updated) => {
          if (generation !== this.actionGeneration) return;
          this.upsertNode(updated);
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.actionError.set(errorMessage(err));
        },
      });
  }

  moveUp(node: RoadmapNode) {
    this.swapPosition(node, -1);
  }

  moveDown(node: RoadmapNode) {
    this.swapPosition(node, 1);
  }

  canMoveUp(node: RoadmapNode): boolean {
    const rows = this.nodes();
    return rows.length > 0 && rows[0].id !== node.id;
  }

  canMoveDown(node: RoadmapNode): boolean {
    const rows = this.nodes();
    return rows.length > 0 && rows[rows.length - 1].id !== node.id;
  }

  private swapPosition(node: RoadmapNode, delta: number) {
    const projectId = this.projectId();
    if (projectId == null || this.busyNodeId() !== null || this.projectSwitching()) return;
    const rows = this.nodes();
    const idx = rows.findIndex((r) => r.id === node.id);
    const otherIdx = idx + delta;
    if (idx < 0 || otherIdx < 0 || otherIdx >= rows.length) return;
    const other = rows[otherIdx];
    const generation = ++this.actionGeneration;
    this.busyNodeId.set(node.id);
    this.actionError.set('');
    this.api.patchRoadmapNode(projectId, node.id, { position: other.position }).subscribe({
      next: () => {
        if (generation !== this.actionGeneration) return;
        this.api
          .patchRoadmapNode(projectId, other.id, { position: node.position })
          .pipe(
            finalize(() => {
              if (generation === this.actionGeneration) this.busyNodeId.set(null);
            }),
          )
          .subscribe({
            next: (patchedOther) => {
              if (generation !== this.actionGeneration) return;
              this.nodes.update((list) => {
                const next = list.map((r) => {
                  if (r.id === node.id) return { ...r, position: other.position };
                  if (r.id === other.id) return patchedOther;
                  return r;
                });
                return sortRoadmapNodes(next);
              });
            },
            error: (err) => {
              if (generation !== this.actionGeneration) return;
              this.actionError.set(errorMessage(err));
              this.load();
            },
          });
      },
      error: (err) => {
        if (generation !== this.actionGeneration) return;
        this.busyNodeId.set(null);
        this.actionError.set(errorMessage(err));
      },
    });
  }

  private upsertNode(node: RoadmapNode) {
    this.nodes.update((rows) => {
      const next = [...rows.filter((r) => r.id !== node.id), node];
      return sortRoadmapNodes(next);
    });
  }
}

export const CANVAS_NODE_W = 180;
export const CANVAS_NODE_H = 72;

export function defaultCanvasX(node: RoadmapNode): number {
  return 40 + node.position * 200;
}

export function defaultCanvasY(node: RoadmapNode): number {
  return 40 + (node.id % 5) * 100;
}

export function sortRoadmapNodes(rows: RoadmapNode[]): RoadmapNode[] {
  return [...rows].sort((a, b) => a.position - b.position || a.id - b.id);
}

/** Empty → null parent; invalid token → undefined. */
export function parseParentId(raw: string): number | null | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  if (!/^[1-9]\d*$/.test(trimmed)) return undefined;
  return Number(trimmed);
}

export function roadmapExportFilenameFromDisposition(header: string | null): string | null {
  if (!header) return null;
  const star = /filename\*=UTF-8''([^;\s]+)/i.exec(header);
  if (star?.[1]) {
    try {
      return decodeURIComponent(star[1]);
    } catch {
      return star[1];
    }
  }
  const quoted = /filename="([^"]+)"/i.exec(header);
  return quoted?.[1] ?? null;
}

export function defaultRoadmapExportFilename(projectId: number): string {
  const d = new Date();
  const ymd = `${d.getUTCFullYear()}${String(d.getUTCMonth() + 1).padStart(2, '0')}${String(d.getUTCDate()).padStart(2, '0')}`;
  return `roadmap-${projectId}-${ymd}.json`;
}

/** Parse comma-separated positive item numbers; empty string → []. Invalid → null. */
export function parseItemNumbers(raw: string): number[] | null {
  const trimmed = raw.trim();
  if (!trimmed) return [];
  const parts = trimmed.split(/[,、\s]+/).filter(Boolean);
  const out: number[] = [];
  for (const part of parts) {
    if (!/^[1-9]\d*$/.test(part)) return null;
    const n = Number(part);
    if (!out.includes(n)) out.push(n);
  }
  return out;
}
