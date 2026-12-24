import { signal, WritableSignal } from '@angular/core';
import { Observable } from 'rxjs';
import { errorMessage } from './api-error';

const SAVE_DEBOUNCE_MS = 300;

export type WorkspaceSettingSyncDeps<K extends string, P, T extends Record<K, P>, R> = {
  /** The parts that keep a local edit of their own across a load. */
  keys: readonly K[];
  empty: () => T;
  clone: (value: T) => T;
  clonePart: (part: P) => P;
  partsEqual: (a: P, b: P) => boolean;
  /** Turns a GET or PUT response into the copy held here. */
  fromResponse: (res: R) => T;
  get: () => Observable<R>;
  put: (body: T) => Observable<R>;
  loadFailure: string;
  saveFailure: string;
};

/**
 * One copy of a setting on the server: loads it, keeps the parts edited here, and saves the whole
 * value a short time after the last edit.
 */
export class WorkspaceSettingSync<K extends string, P, T extends Record<K, P>, R> {
  readonly value: WritableSignal<T>;
  readonly loadError: WritableSignal<string>;
  readonly saveError: WritableSignal<string>;
  private confirmed: T;
  private loadGeneration = 0;
  private saveGeneration = 0;
  private timer?: ReturnType<typeof setTimeout>;
  /** True when a debounced PUT of the whole value should run. */
  private saveQueued = false;
  /** True after at least one successful GET so PUT never ships empty sibling parts. */
  private hydrated = false;
  /** The edits made before that GET, to be made again on what it brings. */
  private earlyEdits: ((value: T) => T)[] = [];

  constructor(private readonly deps: WorkspaceSettingSyncDeps<K, P, T, R>) {
    this.value = signal(deps.empty());
    this.loadError = signal('');
    this.saveError = signal('');
    this.confirmed = deps.empty();
  }

  /** Drops a save that waits, and ignores the answers still on their way. */
  dispose() {
    this.clearTimer();
    this.bumpLoadGeneration();
  }

  /** A loaded value that must not be read again yet: a save has not ended, or its failure is on screen. */
  unsettled(): boolean {
    return (
      this.hydrated && this.loadError() === '' && (this.saveQueued || this.saveError() !== '')
    );
  }

  load(options?: { force?: boolean }) {
    const force = options?.force === true;
    const hadQueuedSave = this.saveQueued || this.timer !== undefined;
    // Invalidate in-flight PUT so a stale body cannot overwrite a fresher GET.
    this.saveGeneration++;
    if (force) {
      this.clearTimer();
      this.saveQueued = false;
    }
    const generation = ++this.loadGeneration;
    this.deps.get().subscribe({
      next: (res) => {
        if (generation !== this.loadGeneration) return;
        const { keys, clone, clonePart, fromResponse } = this.deps;
        const incoming = fromResponse(res);
        const dirtyKeys = keys.filter((key) => !force && this.isDirty(key));
        const next = clone(incoming);
        const confirmed = clone(incoming);
        const edited = this.hydrated
          ? this.value()
          : this.earlyEdits.reduce((value, change) => change(value), clone(incoming));
        for (const key of dirtyKeys) {
          (next as Record<K, P>)[key] = clonePart(edited[key]);
          if (this.hydrated) {
            (confirmed as Record<K, P>)[key] = clonePart(this.confirmed[key]);
          }
        }
        this.earlyEdits = [];
        this.confirmed = confirmed;
        this.value.set(next);
        this.hydrated = true;
        this.loadError.set('');
        this.saveError.set('');
        if (dirtyKeys.length > 0 || hadQueuedSave || this.saveQueued) {
          this.scheduleSave();
        }
      },
      error: () => {
        if (generation !== this.loadGeneration) return;
        this.loadError.set(this.deps.loadFailure);
      },
    });
  }

  /** Changes `value` and saves it. `change` runs again when the first GET arrives after it. */
  edit(change: (value: T) => T) {
    if (this.hydrated) {
      this.bumpLoadGeneration();
    } else {
      this.earlyEdits.push(change);
    }
    this.value.update(change);
    this.scheduleSave();
  }

  /** Applies one change to both the confirmed value and `value`; it does not count as an edit. */
  rewrite(change: (value: T) => T) {
    this.confirmed = change(this.confirmed);
    this.value.update(change);
  }

  private isDirty(key: K): boolean {
    return !this.deps.partsEqual(this.value()[key], this.confirmed[key]);
  }

  private bumpLoadGeneration() {
    this.loadGeneration++;
    this.saveGeneration++;
  }

  private scheduleSave() {
    this.clearTimer();
    this.saveQueued = true;
    this.timer = setTimeout(() => this.flushSave(), SAVE_DEBOUNCE_MS);
  }

  private flushSave() {
    this.timer = undefined;
    // Wait for the first GET so the other parts are not PUT as empty defaults.
    if (!this.hydrated) return;
    const generation = ++this.saveGeneration;
    const { clone, fromResponse, put } = this.deps;
    const payload = clone(this.value());
    put(payload).subscribe({
      next: (res) => {
        if (generation !== this.saveGeneration) return;
        this.saveQueued = false;
        const next = fromResponse(res);
        this.confirmed = next;
        this.value.set(clone(next));
        this.saveError.set('');
      },
      error: (error: unknown) => {
        if (generation !== this.saveGeneration) return;
        this.saveQueued = false;
        this.value.set(clone(this.confirmed));
        this.saveError.set(errorMessage(error) || this.deps.saveFailure);
      },
    });
  }

  private clearTimer() {
    if (this.timer !== undefined) {
      clearTimeout(this.timer);
      this.timer = undefined;
    }
  }
}
