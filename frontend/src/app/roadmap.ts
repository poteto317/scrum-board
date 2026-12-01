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
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { DomSanitizer, SafeResourceUrl } from '@angular/platform-browser';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { AuthSession } from './auth-session';
import { Subscription, finalize } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { RoadmapEdit, RoadmapView } from './models';
import { ProjectSession } from './project-session';
import { bindProjectSwitchReload } from './project-switch-reload';

@Component({
  selector: 'app-roadmap',
  imports: [RouterLink, ReactiveFormsModule, ActiveProjectContext],
  templateUrl: './roadmap.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './roadmap.css',
})
export class Roadmap implements OnInit {
  private readonly api = inject(Api);
  private readonly projectSession = inject(ProjectSession);
  private readonly auth = inject(AuthSession);
  private readonly route = inject(ActivatedRoute);
  private readonly destroyRef = inject(DestroyRef);
  private readonly sanitizer = inject(DomSanitizer);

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

  readonly embedUrl = signal<string | null>(null);
  readonly safeEmbedUrl = computed<SafeResourceUrl | null>(() => {
    const url = this.embedUrl();
    if (!url || !isAllowedDrawMyMapEmbedUrl(url)) return null;
    return this.sanitizer.bypassSecurityTrustResourceUrl(url);
  });
  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly exporting = signal(false);
  readonly embedSaving = signal(false);
  readonly embedError = signal('');

  readonly embedUrlInput = new FormControl('', { nonNullable: true });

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
      this.loadGeneration++;
      this.actionGeneration++;
    });
  }

  load() {
    this.fetchEmbed(false);
  }

  exportDrawMyMap() {
    const projectId = this.projectId();
    if (
      projectId == null ||
      this.exporting() ||
      this.projectSwitching() ||
      this.loading() ||
      !!this.error()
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
    this.fetchEmbed(true);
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

  saveEmbedUrl() {
    const projectId = this.projectId();
    if (projectId == null || !this.canEditRoadmap() || this.embedSaving() || this.projectSwitching()) {
      return;
    }
    const raw = this.embedUrlInput.value.trim();
    if (raw !== '' && !isAllowedDrawMyMapEmbedUrl(raw)) {
      this.embedError.set(
        'draw-my-map の共有閲覧 URL（https・パスに /share/ を含む）を指定してください。',
      );
      return;
    }
    const generation = ++this.actionGeneration;
    this.embedSaving.set(true);
    this.embedError.set('');
    this.api
      .patchProject(projectId, { drawMyMapEmbedUrl: raw })
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.embedSaving.set(false);
        }),
      )
      .subscribe({
        next: () => {
          if (generation !== this.actionGeneration) return;
          this.reloadEmbedAfterPatch();
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.embedError.set(errorMessage(err));
        },
      });
  }

  clearEmbedUrl() {
    const projectId = this.projectId();
    if (projectId == null || !this.canEditRoadmap() || this.embedSaving() || this.projectSwitching()) {
      return;
    }
    const generation = ++this.actionGeneration;
    this.embedSaving.set(true);
    this.embedError.set('');
    this.api
      .patchProject(projectId, { drawMyMapEmbedUrl: '' })
      .pipe(
        finalize(() => {
          if (generation === this.actionGeneration) this.embedSaving.set(false);
        }),
      )
      .subscribe({
        next: () => {
          if (generation !== this.actionGeneration) return;
          this.embedUrlInput.setValue('');
          this.reloadEmbedAfterPatch();
        },
        error: (err) => {
          if (generation !== this.actionGeneration) return;
          this.embedError.set(errorMessage(err));
        },
      });
  }

  private reloadEmbedAfterPatch() {
    const projectId = this.projectId();
    if (projectId == null) return;
    const generation = ++this.loadGeneration;
    this.api.getRoadmapEmbed(projectId).subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        const url = sanitizeEmbedUrl(res.embedUrl);
        this.embedUrl.set(url);
        this.embedUrlInput.setValue(url ?? '');
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.embedError.set(errorMessage(err));
      },
    });
  }

  private projectId(): number | null {
    const guest = this.guestProjectId();
    if (guest != null) return guest;
    const id = this.projectSession.activeId();
    return id != null && id > 0 ? id : null;
  }

  private fetchEmbed(projectSwitch: boolean) {
    const projectId = this.projectId();
    if (projectId == null) {
      this.embedUrl.set(null);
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
      this.exporting.set(false);
      this.actionError.set('');
      this.embedError.set('');
    }
    this.loading.set(true);
    this.error.set('');
    const req = this.api.getRoadmapEmbed(projectId).pipe(
      finalize(() => {
        if (generation === this.loadGeneration) this.loading.set(false);
      }),
    );
    const sub = req.subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        const url = sanitizeEmbedUrl(res.embedUrl);
        this.embedUrl.set(url);
        this.embedUrlInput.setValue(url ?? '');
        this.error.set('');
        this.projectSession.endSwitch();
      },
      error: (err) => {
        if (generation !== this.loadGeneration) return;
        this.embedUrl.set(null);
        this.error.set(errorMessage(err));
        this.projectSession.endSwitch();
      },
    });
    if (projectSwitch) {
      this.projectSwitchSub = sub;
    }
  }
}

/** https with "/share/" in the path (query/fragment alone do not qualify). */
export function isAllowedDrawMyMapEmbedUrl(raw: string): boolean {
  const s = raw.trim();
  if (!s) return false;
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return false;
  }
  return (
    u.protocol === 'https:' &&
    !u.username &&
    !u.password &&
    s.length <= 2048 &&
    u.pathname.includes('/share/')
  );
}

function sanitizeEmbedUrl(raw: string | null | undefined): string | null {
  if (raw == null || !isAllowedDrawMyMapEmbedUrl(raw)) return null;
  return raw;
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