import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  HostListener,
  inject,
  Injector,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, RouterLink } from '@angular/router';
import {
  catchError,
  combineLatest,
  EMPTY,
  map,
  startWith,
  Subject,
  switchMap,
  takeUntil,
} from 'rxjs';
import { Api } from './api';
import { conflictBody, errorMessage } from './api-error';
import { DescriptionRichText } from './description-rich-text';
import type { ProjectTechDoc, ProjectTechFields } from './models';
import { parseProjectQueryParam, PROJECT_QUERY_NOT_FOUND } from './project-query';
import { ProjectSession } from './project-session';

/** Same limit, in code points, as the server. */
export const TECH_FIELD_MAX_LEN = 10000;

const SECTIONS: readonly { key: keyof ProjectTechFields; label: string; placeholder: string }[] = [
  {
    key: 'techStack',
    label: '技術スタック',
    placeholder: '- 言語とフレームワーク\n- データベース',
  },
  { key: 'infrastructure', label: 'インフラ', placeholder: '- 動かしている場所\n- デプロイの方法' },
  { key: 'environments', label: '環境', placeholder: '- 本番の URL\n- 開発環境の始め方' },
  { key: 'notes', label: 'その他', placeholder: '' },
];

/** What is written about the technology of one project, whichever project is active. */
@Component({
  selector: 'app-project-tech',
  imports: [RouterLink, DescriptionRichText],
  templateUrl: './project-tech.html',
  styleUrl: './project-tech.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProjectTechPage {
  private readonly api = inject(Api);
  private readonly session = inject(ProjectSession);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private readonly reload$ = new Subject<void>();
  /** Another project, or the same one again: what is still under way no longer counts. */
  private readonly restarted$ = new Subject<void>();
  private readonly editButton = viewChild<ElementRef<HTMLButtonElement>>('editButton');
  private readonly heading = viewChild<ElementRef<HTMLHeadingElement>>('heading');
  private readonly form = viewChild<ElementRef<HTMLFormElement>>('form');

  protected readonly sections = SECTIONS;
  readonly projectId = signal(0);
  readonly loadError = signal('');
  /** The saved document the draft is compared with, and whose version a save sends. */
  readonly base = signal<ProjectTechDoc | null>(null);
  /** null while reading. */
  readonly draft = signal<ProjectTechFields | null>(null);
  /** Fields that someone else changed as well, as they saved them. */
  readonly theirs = signal<Partial<ProjectTechFields>>({});
  readonly saving = signal(false);
  readonly saveError = signal('');
  readonly notice = signal('');

  readonly projectName = computed(
    () =>
      this.session.projects().find((p) => p.id === this.projectId())?.name ??
      `プロジェクト #${this.projectId()}`,
  );
  readonly dirty = computed(() => {
    const draft = this.draft();
    const base = this.base();
    return !!draft && !!base && SECTIONS.some(({ key }) => draft[key] !== base[key]);
  });
  readonly tooLong = computed(() => {
    const draft = this.draft();
    return new Set(
      SECTIONS.filter(({ key }) => draft && [...draft[key]].length > TECH_FIELD_MAX_LEN).map(
        ({ key }) => key,
      ),
    );
  });

  constructor() {
    combineLatest([
      inject(ActivatedRoute).paramMap.pipe(
        map((params) => parseProjectQueryParam(params.get('id'))),
      ),
      this.reload$.pipe(startWith(undefined)),
    ])
      .pipe(
        switchMap(([id]) => {
          this.restart(id.kind === 'ok' ? id.id : 0);
          if (id.kind !== 'ok') {
            this.loadError.set(PROJECT_QUERY_NOT_FOUND);
            return EMPTY;
          }
          return this.api.projectTechDoc(id.id).pipe(
            catchError((e) => {
              this.loadError.set(errorMessage(e, '技術情報を読み込めませんでした。'));
              return EMPTY;
            }),
          );
        }),
        takeUntilDestroyed(),
      )
      .subscribe((doc) => this.base.set(doc));
  }

  private restart(projectId: number) {
    this.restarted$.next();
    this.projectId.set(projectId);
    this.loadError.set('');
    this.base.set(null);
    this.closeEditor();
    this.saving.set(false);
    this.notice.set('');
  }

  private closeEditor() {
    this.draft.set(null);
    this.theirs.set({});
    this.saveError.set('');
  }

  load() {
    // The button that was pressed goes away.
    this.heading()?.nativeElement.focus();
    this.reload$.next();
  }

  edit() {
    const base = this.base();
    if (!base) return;
    const { techStack, infrastructure, environments, notes } = base;
    this.notice.set('');
    this.draft.set({ techStack, infrastructure, environments, notes });
    this.afterRender(() => this.form()?.nativeElement.querySelector('textarea')?.focus());
  }

  protected describedBy(key: keyof ProjectTechFields): string | null {
    const ids = [
      this.tooLong().has(key) ? `tech-${key}-error` : '',
      this.theirs()[key] !== undefined ? `tech-${key}-theirs` : '',
    ];
    return ids.filter(Boolean).join(' ') || null;
  }

  change(key: keyof ProjectTechFields, value: string) {
    this.draft.update((draft) => draft && { ...draft, [key]: value });
  }

  cancel() {
    if (this.saving()) return;
    if (this.dirty() && !window.confirm('未保存の変更があります。変更を破棄しますか？')) return;
    this.closeEditor();
    this.focusEditButton();
  }

  save() {
    const draft = this.draft();
    const base = this.base();
    if (!draft || !base || this.saving()) return;
    const [tooLong] = this.tooLong();
    if (tooLong) {
      this.form()?.nativeElement.querySelector<HTMLElement>(`#tech-${tooLong}`)?.focus();
      return;
    }
    if (!this.dirty()) {
      this.closeEditor();
      this.focusEditButton();
      return;
    }
    this.saving.set(true);
    this.saveError.set('');
    this.api
      .saveProjectTechDoc(this.projectId(), { ...draft, version: base.version })
      .pipe(takeUntil(this.restarted$), takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (saved) => {
          this.saving.set(false);
          this.base.set(saved);
          this.closeEditor();
          this.notice.set('保存しました。');
          this.focusEditButton();
        },
        error: (e) => {
          this.saving.set(false);
          const current = conflictBody<{ current?: ProjectTechDoc }>(e)?.current;
          if (current) this.merge(draft, base, current);
          this.saveError.set(errorMessage(e, '保存に失敗しました。'));
        },
      });
  }

  /**
   * Continue from what someone else saved. A field left alone takes their text, or the next save would
   * put the old one back. A field changed here keeps the draft, with their text next to it.
   */
  private merge(draft: ProjectTechFields, base: ProjectTechDoc, current: ProjectTechDoc) {
    const merged = { ...draft };
    const theirs = { ...this.theirs() };
    for (const { key } of SECTIONS) {
      if (current[key] === base[key]) continue;
      if (draft[key] === base[key]) merged[key] = current[key];
      if (merged[key] === current[key]) delete theirs[key];
      else theirs[key] = current[key];
    }
    this.base.set(current);
    this.draft.set(merged);
    this.theirs.set(theirs);
  }

  private focusEditButton() {
    this.afterRender(() => this.editButton()?.nativeElement.focus());
  }

  private afterRender(run: () => void) {
    afterNextRender({ read: run }, { injector: this.injector });
  }

  canLeave(): boolean {
    if (this.saving()) {
      return window.confirm(
        '保存中です。移動すると保存が中断される可能性があります。移動しますか？',
      );
    }
    if (!this.dirty()) return true;
    return window.confirm('未保存の変更があります。変更を破棄して移動しますか？');
  }

  @HostListener('window:beforeunload', ['$event'])
  beforeUnload(event: BeforeUnloadEvent) {
    if (this.dirty() || this.saving()) {
      event.preventDefault();
      event.returnValue = '';
    }
  }
}
