import { signal, Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { NEVER, of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { AuthSession } from './auth-session';
import { Backlog } from './backlog';
import { Board } from './board';
import { DescriptionBlocksEditor } from './description-blocks-editor';
import { ItemComments } from './item-comments';
import { ProjectAiChat } from './project-ai-chat';
import { ProjectSession } from './project-session';
import { stubDialog } from './test/dialog-stub';
import { TRIAL_NO_FILES } from './trial';

const columns = [{ id: 1, name: 'Todo', position: 0 }];
const settings = { cardLayout: 'pack', activeProjectId: 1 };
const comment = { id: 1, itemId: 10, author: 'u', body: 'b', createdByUserId: 1 };
const upload = vi.fn((..._args: unknown[]) => NEVER);
const api = {
  uploadAttachment: upload,
  uploadProjectAIChatImage: upload,
  listAttachments: () => of([]),
  listComments: () => of({ comments: [comment], nextBefore: 0 }),
  linkPreviews: () => of({ previews: {} }),
  backlog: () => of({ items: [] }),
  board: () => of({ columns, items: [], settings }),
  listCommandTemplates: () => of({ templates: [] }),
  listItemTemplates: () => of({ templates: [] }),
  listItemCommandTemplatesByNumber: () => of({ templates: [] }),
  listLabels: () => of({ labels: [] }),
  listFilter: () => of({ board: {}, backlog: {} }),
  getLatestProjectAIChat: () => of({ conversation: null, messages: [] }),
  listProjectAIConversations: () => of([]),
  getAICredits: () => of({ unlimited: true, configured: true }),
};

type Place = {
  name: string;
  component: Type<unknown>;
  inputs?: Record<string, unknown>;
  open?: (component: never) => void;
  field: string;
  drops: boolean;
};
const places: Place[] = [
  {
    name: 'description and solution',
    component: DescriptionBlocksEditor,
    inputs: { value: 'text', itemNumber: 3, projectId: 1, attachmentField: 'description' },
    field: 'textarea',
    drops: true,
  },
  {
    name: 'new comment',
    component: ItemComments,
    inputs: { number: 3, projectId: 1 },
    field: '.compose textarea',
    drops: true,
  },
  {
    name: 'new item on the board',
    component: Board,
    open: (c: Board) => c.openItem(),
    field: '#card-description',
    drops: false,
  },
  {
    name: 'new item in the backlog',
    component: Backlog,
    open: (c: Backlog) => c.openItem(),
    field: '#backlog-card-description',
    drops: false,
  },
  {
    name: 'AI chat',
    component: ProjectAiChat,
    inputs: { projectId: 1, focusItem: null },
    field: '#ai-chat-input',
    drops: true,
  },
];

describe('files during a trial', () => {
  let restoreDialog: () => void;

  beforeEach(() => {
    restoreDialog = stubDialog();
    upload.mockClear();
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    restoreDialog();
  });

  async function open(place: Place, trialEndsAt?: string) {
    const user = signal({ id: 1, displayName: 'u', role: 'member', trialEndsAt });
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        { provide: Api, useValue: api },
        {
          provide: AuthSession,
          useValue: { user, status: () => 'authenticated', isAdmin: () => false },
        },
      ],
    });
    TestBed.inject(ProjectSession).activeId.set(1);
    const f = TestBed.createComponent(place.component);
    for (const [name, value] of Object.entries(place.inputs ?? {})) {
      f.componentRef.setInput(name, value);
    }
    const settle = async () => {
      f.detectChanges();
      await f.whenStable();
      f.detectChanges();
    };
    await settle();
    place.open?.(f.componentInstance as never);
    await settle();
    const el = f.nativeElement as HTMLElement;
    const send = async (kind: 'paste' | 'drop', files: File[]) => {
      const event = new Event(kind, { bubbles: true, cancelable: true });
      const data = { files, items: [], types: files.length ? ['Files'] : [], getData: () => '' };
      Object.defineProperty(event, kind === 'paste' ? 'clipboardData' : 'dataTransfer', {
        value: data,
      });
      el.querySelector(place.field)!.dispatchEvent(event);
      await settle();
      return event;
    };
    const alerts = () =>
      [...el.querySelectorAll('[role="alert"]')].map((a) => a.textContent?.trim());
    return { el, send, alerts };
  }
  const image = () => new File(['x'], 'a.png', { type: 'image/png' });

  describe.each(places)('$name', (place) => {
    it('offers no button and refuses what is pasted or dropped', async () => {
      const { el, send, alerts } = await open(place, '2026-12-26T05:05:00Z');
      expect(el.querySelector('input[type="file"]')).toBeNull();
      const text = await send('paste', []);
      expect(text.defaultPrevented).toBe(false);
      expect(alerts()).not.toContain(TRIAL_NO_FILES);
      for (const kind of place.drops ? (['drop', 'paste'] as const) : (['paste'] as const)) {
        const file = await send(kind, [image()]);
        expect(file.defaultPrevented).toBe(true);
        expect(alerts()).toContain(TRIAL_NO_FILES);
      }
      expect(upload).not.toHaveBeenCalled();
    });

    it('takes files from everyone else', async () => {
      const { el, send, alerts } = await open(place);
      expect(el.querySelector('input[type="file"]')).toBeTruthy();
      await send('paste', [image()]);
      expect(alerts()).not.toContain(TRIAL_NO_FILES);
    });
  });
});
