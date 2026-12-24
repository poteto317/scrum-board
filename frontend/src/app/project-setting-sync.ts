import {
  DestroyRef,
  Signal,
  WritableSignal,
  computed,
  effect,
  signal,
  untracked,
} from '@angular/core';
import { Observable } from 'rxjs';
import { WorkspaceSettingSync, WorkspaceSettingSyncDeps } from './workspace-setting-sync';

export type ProjectSettingSyncDeps<K extends string, P, T extends Record<K, P>, R> = Omit<
  WorkspaceSettingSyncDeps<K, P, T, R>,
  'get' | 'put'
> & {
  destroyRef: DestroyRef;
  /** The project on screen: undefined while not known yet, null when none is usable. */
  projectId: Signal<number | null | undefined>;
  /** Emits when the user logs in or out, or is replaced: nothing kept here may stay. */
  subjectCleared$: Observable<void>;
  get: (projectId: number) => Observable<R>;
  put: (projectId: number, body: T) => Observable<R>;
};

type Copy<K extends string, P, T extends Record<K, P>, R> = {
  /** Where `sync` loads and saves. Null until the project is known. */
  projectId: number | null;
  sync: WorkspaceSettingSync<K, P, T, R>;
};

/**
 * What the header menu and the list filter share: a setting the user keeps for each project. Every
 * project has its own copy, so a save that is still waiting or on its way when the user switches
 * goes to the project it was made in. The copy of the project on screen is the one seen here.
 */
export class ProjectSettingSync<K extends string, P, T extends Record<K, P>, R> {
  private readonly copies = signal<ReadonlyMap<number, Copy<K, P, T, R>>>(new Map());
  /** Takes the edits made before the project is known, and then becomes the copy of that project. */
  private readonly early: WritableSignal<Copy<K, P, T, R>>;
  /** Counts the changes of user, so that the same project is loaded again for the next one. */
  private readonly epoch = signal(0);
  /** Set by the first load(): a screen that only prunes labels must not send requests. */
  private readonly wanted = signal(false);
  /** The project loaded last by coming on screen. */
  private followed: number | null = null;

  private readonly current: Signal<WorkspaceSettingSync<K, P, T, R>>;
  readonly value: Signal<T>;
  readonly loadError: Signal<string>;
  readonly saveError: Signal<string>;

  constructor(private readonly deps: ProjectSettingSyncDeps<K, P, T, R>) {
    this.early = signal(this.create());
    this.current = computed(() => {
      const id = deps.projectId();
      const copy = id == null ? undefined : this.copies().get(id);
      return (copy ?? this.early()).sync;
    });
    this.value = computed(() => this.current().value());
    this.loadError = computed(() => this.current().loadError());
    this.saveError = computed(() => this.current().saveError());
    effect(() => {
      this.epoch();
      const id = deps.projectId();
      if (this.wanted()) untracked(() => this.follow(id));
    });
    const subscription = deps.subjectCleared$.subscribe(() => this.reset());
    deps.destroyRef.onDestroy(() => {
      subscription.unsubscribe();
      this.disposeAll();
    });
  }

  /** Loads the project on screen, now or as soon as it is known, and each one switched to later. */
  load(options?: { force?: boolean }) {
    this.wanted.set(true);
    const id = this.deps.projectId();
    if (id == null) return;
    this.followed = id;
    this.ensureCopy(id).sync.load(options);
  }

  /**
   * Changes the setting of the project on screen and saves it. Without any project it does nothing.
   * `change` may run again on what the first load brings, so it must set a state and not toggle one.
   */
  edit(change: (value: T) => T) {
    const id = this.deps.projectId();
    if (id === null) return;
    const copy = id === undefined ? this.early() : this.ensureCopy(id);
    copy.sync.edit(change);
  }

  /** Applies one change to every project held here; it does not count as an edit. */
  rewrite(change: (value: T) => T) {
    this.early().sync.rewrite(change);
    for (const { sync } of this.copies().values()) sync.rewrite(change);
  }

  private follow(id: number | null | undefined) {
    if (id === null) this.renewEarly();
    if (id === this.followed) return;
    this.followed = id ?? null;
    if (id == null) return;
    const { sync } = this.ensureCopy(id);
    // Reading again would hide the message of a failed save, or race with one on its way.
    if (!sync.unsettled()) sync.load();
  }

  /** The copy of the project, made from the early edits when there is none yet. */
  private ensureCopy(id: number): Copy<K, P, T, R> {
    const known = this.copies().get(id);
    if (known) return known;
    const copy = this.early();
    copy.projectId = id;
    this.copies.update((copies) => new Map(copies).set(id, copy));
    this.early.set(this.create());
    return copy;
  }

  private create(): Copy<K, P, T, R> {
    const { get, put, ...deps } = this.deps;
    // A copy without a project is never loaded, and nothing is saved before a load.
    const copy: Copy<K, P, T, R> = {
      projectId: null,
      sync: new WorkspaceSettingSync({
        ...deps,
        get: () => get(copy.projectId!),
        put: (body) => put(copy.projectId!, body),
      }),
    };
    return copy;
  }

  private renewEarly() {
    this.early().sync.dispose();
    this.early.set(this.create());
  }

  private reset() {
    this.disposeAll();
    this.copies.set(new Map());
    this.early.set(this.create());
    this.followed = null;
    this.epoch.update((n) => n + 1);
  }

  private disposeAll() {
    this.early().sync.dispose();
    for (const { sync } of this.copies().values()) sync.dispose();
  }
}
