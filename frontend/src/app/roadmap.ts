import { ActiveProjectContext } from './active-project-context';
import {
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Subscription, finalize, map, mergeMap, of } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { textLimit } from './form-validation';
import { formatItemNumber } from './item-number';
import { Modal } from './modal';
import {
  ROADMAP_NODE_DESCRIPTION_MAX,
  ROADMAP_NODE_TITLE_MAX,
  RoadmapNode,
  RoadmapNodeStatus,
  roadmapStatusLabel,
} from './models';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

@Component({
  selector: 'app-roadmap',
  imports: [RouterLink, ReactiveFormsModule, Modal, ActiveProjectContext],
  templateUrl: './roadmap.html',
  styleUrl: './roadmap.css',
})
export class Roadmap implements OnInit {
  readonly formatItemNumber = formatItemNumber;
  readonly statusLabel = roadmapStatusLabel;

  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly destroyRef = inject(DestroyRef);

  readonly projectSwitching = computed(() => this.projectSession.switching());
  private loadGeneration = 0;
  private actionGeneration = 0;
  private projectSwitchSub?: Subscription;

  readonly nodes = signal<RoadmapNode[]>([]);
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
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
  });

  ngOnInit() {
    this.load();
    bindProjectSwitchReload(this.projectSession, this.destroyRef, () =>
      this.reloadForProjectSwitch(),
    );
    this.destroyRef.onDestroy(() => {
      this.projectSwitchSub?.unsubscribe();
      this.loadGeneration++;
      this.actionGeneration++;
    });
  }

  load() {
    this.fetchNodes(false);
  }

  /** @internal project-switch reload with stale-response protection. */
  reloadForProjectSwitch() {
    this.fetchNodes(true);
  }

  private projectId(): number | null {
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
      this.closeEditor();
      this.busyNodeId.set(null);
      this.actionError.set('');
    }
    this.loading.set(true);
    this.error.set('');
    const req = this.api.listRoadmapNodes(projectId).pipe(
      finalize(() => {
        if (generation === this.loadGeneration) this.loading.set(false);
      }),
    );
    const sub = req.subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        this.nodes.set(sortRoadmapNodes(res.nodes ?? []));
        this.error.set('');
        this.projectSession.endSwitch();
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.nodes.set([]);
        this.error.set(errorMessage(err));
        this.projectSession.endSwitch();
      },
    });
    if (projectSwitch) {
      this.projectSwitchSub = sub;
    }
  }

  openCreate() {
    if (this.loading() || this.editorSaving() || this.projectSwitching()) return;
    this.editingId.set(null);
    this.editorForm.reset({ title: '', description: '', itemNumbers: '' });
    this.editorError.set('');
    this.editorOpen.set(true);
  }

  openEdit(node: RoadmapNode) {
    if (this.busyNodeId() !== null || this.editorSaving() || this.projectSwitching()) return;
    this.editingId.set(node.id);
    const numbers = node.items.map((i) => String(i.number)).join(', ');
    this.editorForm.reset({
      title: node.title,
      description: node.description ?? '',
      itemNumbers: numbers,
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
    const { title, description, itemNumbers } = this.editorForm.getRawValue();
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
    const generation = ++this.actionGeneration;
    this.editorSaving.set(true);
    this.editorError.set('');
    const finish = (node: RoadmapNode) => {
      if (generation !== this.actionGeneration) return;
      this.upsertNode(node);
      this.closeEditor();
    };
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
        this.actionError.set(errorMessage(err));      },
    });
  }

  private upsertNode(node: RoadmapNode) {
    this.nodes.update((rows) => {
      const next = [...rows.filter((r) => r.id !== node.id), node];
      return sortRoadmapNodes(next);
    });
  }
}

export function sortRoadmapNodes(rows: RoadmapNode[]): RoadmapNode[] {
  return [...rows].sort((a, b) => a.position - b.position || a.id - b.id);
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