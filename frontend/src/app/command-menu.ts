import { afterNextRender, Injector, NgZone, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { scopedProjectId } from './api-query';
import { AppOrigin } from './app-origin';
import { CommandTemplate, resolveCommand } from './command-template';
import { CopyCommandFeedback } from './copy-command-feedback';
import { itemDetailUrl } from './item-link';

const MENU_MAX_HEIGHT = 240;
const MENU_GAP = 4;
const VIEWPORT_MARGIN = 8;

/** Fixed coordinates under the button, or above it when there is more room there. */
export function commandMenuPosition(
  rect: { top: number; bottom: number; right: number },
  viewport: { width: number; height: number },
): Record<string, string> {
  const spaceBelow = viewport.height - rect.bottom - MENU_GAP;
  const openUp = spaceBelow < MENU_MAX_HEIGHT && rect.top > spaceBelow;
  const right = `${Math.max(VIEWPORT_MARGIN, viewport.width - rect.right)}px`;
  return openUp
    ? {
        top: 'auto',
        bottom: `${Math.max(VIEWPORT_MARGIN, viewport.height - rect.top + MENU_GAP)}px`,
        left: 'auto',
        right,
      }
    : { top: `${rect.bottom + MENU_GAP}px`, bottom: 'auto', left: 'auto', right };
}

export function isInsideCommandMenu(target: EventTarget | null): boolean {
  return target instanceof Element && target.closest('.copy-command') !== null;
}

export type CommandMenuDeps = {
  api: Api;
  appOrigin: AppOrigin;
  commandCopy: CopyCommandFeedback;
  zone: NgZone;
  injector: Injector;
};

/**
 * The "copy command" menu of a list of cards: which card it is open for, what it shows, and copying.
 * The template wraps each card's button and menu in `.copy-command` (a click inside does not close it)
 * and puts `.command-menu-open` on the open card (the list scrolls it into view).
 */
export class CommandMenu {
  readonly openItemId = signal<number | null>(null);
  readonly templates = signal<CommandTemplate[]>([]);
  readonly error = signal('');
  readonly loading = signal(false);
  readonly style = signal<Record<string, string>>({});
  /** A result of an earlier open (or one closed since) is dropped. */
  private generation = 0;

  constructor(private readonly deps: CommandMenuDeps) {}

  toggle(itemId: number, itemNumber: number, projectId: number, event: Event) {
    event.preventDefault();
    event.stopPropagation();
    const opening = this.openItemId() !== itemId;
    if (!opening) {
      this.close();
      return;
    }
    const button = event.currentTarget;
    if (!(button instanceof HTMLElement)) return;
    const generation = ++this.generation;
    const scopedId = scopedProjectId(projectId);
    const listPromise = firstValueFrom(
      this.deps.api.listItemCommandTemplatesByNumber(itemNumber, scopedId),
    );

    // Preserve user activation: write ClipboardItem during the click, resolve text after fetch.
    if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
      const textPromise = listPromise.then(async (res) => {
        const templates = res?.templates ?? [];
        if (templates.length !== 1) {
          throw new Error('not-single');
        }
        const origin = await this.deps.appOrigin.resolve();
        return resolveCommand(templates[0].template, itemDetailUrl(origin, itemNumber, scopedId));
      });
      void navigator.clipboard
        .write([new ClipboardItem({ 'text/plain': textPromise })])
        .then(() => {
          this.deps.zone.run(() => {
            if (generation !== this.generation) return;
            this.deps.commandCopy.announce(true);
            this.close();
          });
        })
        .catch(() => {
          this.deps.zone.run(() => {
            if (generation !== this.generation) return;
            this.openAfterList(itemId, itemNumber, scopedId, button, generation, listPromise);
          });
        });
      return;
    }

    this.openAfterList(itemId, itemNumber, scopedId, button, generation, listPromise);
  }

  copy(templateText: string, number: number, projectId: number | undefined, event: Event) {
    event.preventDefault();
    event.stopPropagation();
    return this.closeAndCopy(templateText, number, projectId);
  }

  close() {
    this.generation++;
    this.openItemId.set(null);
    this.style.set({});
    this.templates.set([]);
    this.error.set('');
    this.loading.set(false);
  }

  /** Leaves a pending clipboard write alone: nothing is open yet. */
  closeIfOpen() {
    if (this.openItemId() === null) return;
    this.close();
  }

  closeOnOutsideClick(target: EventTarget | null) {
    if (isInsideCommandMenu(target)) return;
    this.close();
  }

  private openAfterList(
    itemId: number,
    itemNumber: number,
    projectId: number | undefined,
    button: HTMLElement,
    generation: number,
    listPromise: Promise<{ templates?: CommandTemplate[] }>,
  ) {
    // Apply .command-menu-open first so hover transform is cleared (it would be the fixed containing block).
    this.style.set({});
    this.templates.set([]);
    this.error.set('');
    this.loading.set(true);
    this.openItemId.set(itemId);
    const stale = () => generation !== this.generation || this.openItemId() !== itemId;
    void listPromise.then(
      (res) => {
        this.deps.zone.run(() => {
          if (stale()) return;
          const templates = res?.templates ?? [];
          this.templates.set(templates);
          this.error.set('');
          this.loading.set(false);
          if (templates.length === 1) {
            void this.closeAndCopy(templates[0].template, itemNumber, projectId);
          }
        });
      },
      (error) => {
        this.deps.zone.run(() => {
          if (stale()) return;
          this.templates.set([]);
          this.error.set(errorMessage(error));
          this.loading.set(false);
        });
      },
    );
    afterNextRender(
      () => {
        if (this.openItemId() !== itemId) return;
        this.style.set(
          commandMenuPosition(button.getBoundingClientRect(), {
            width: window.innerWidth,
            height: window.innerHeight,
          }),
        );
      },
      { injector: this.deps.injector },
    );
  }

  private async closeAndCopy(templateText: string, number: number, projectId?: number) {
    this.close();
    const origin = await this.deps.appOrigin.resolve();
    const scopedId = scopedProjectId(projectId);
    return this.deps.commandCopy.copyResolved(templateText, number, origin, scopedId);
  }
}
