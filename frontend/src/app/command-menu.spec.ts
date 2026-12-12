import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Injector, NgZone } from '@angular/core';
import { of, Subject } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CommandMenu, commandMenuPosition, isInsideCommandMenu } from './command-menu';
import { CommandMenuList } from './command-menu-list';

const viewport = { width: 1000, height: 800 };

describe('commandMenuPosition', () => {
  it('opens below the button, aligned to its right edge', () => {
    expect(commandMenuPosition({ top: 100, bottom: 120, right: 900 }, viewport)).toEqual({
      top: '124px',
      bottom: 'auto',
      left: 'auto',
      right: '100px',
    });
  });

  it('opens above when there is less room below than above', () => {
    expect(commandMenuPosition({ top: 700, bottom: 720, right: 900 }, viewport)).toEqual({
      top: 'auto',
      bottom: '104px',
      left: 'auto',
      right: '100px',
    });
  });

  it('keeps 8px from the edges of the viewport', () => {
    expect(commandMenuPosition({ top: 820, bottom: 840, right: 999 }, viewport)).toMatchObject({
      bottom: '8px',
      right: '8px',
    });
  });
});

describe('CommandMenu', () => {
  const two = [
    { id: 1, name: 'one', template: 'a' },
    { id: 2, name: 'two', template: 'b' },
  ];

  function setup(list = vi.fn(() => of({ templates: two }) as unknown)) {
    const announce = vi.fn();
    const menu = new CommandMenu({
      api: { listItemCommandTemplatesByNumber: list } as never,
      appOrigin: { resolve: async () => 'https://example.test' } as never,
      commandCopy: { announce, copyResolved: vi.fn() } as never,
      zone: TestBed.inject(NgZone),
      injector: TestBed.inject(Injector),
    });
    const button = document.createElement('button');
    const event = { preventDefault() {}, stopPropagation() {}, currentTarget: button } as never;
    return { menu, list, announce, open: () => menu.toggle(10, 5, 1, event) };
  }

  it('opens for a card and closes on the second toggle', async () => {
    const { menu, open } = setup();
    open();
    await Promise.resolve();
    await Promise.resolve();
    expect(menu.openItemId()).toBe(10);
    expect(menu.templates()).toEqual(two);
    open();
    expect(menu.openItemId()).toBeNull();
    expect(menu.templates()).toEqual([]);
  });

  it('drops a list that arrives after the menu was closed', async () => {
    const pending = new Subject<{ templates: typeof two }>();
    const { menu, open } = setup(vi.fn(() => pending));
    open();
    menu.close();
    pending.next({ templates: two });
    pending.complete();
    await Promise.resolve();
    await Promise.resolve();
    expect(menu.templates()).toEqual([]);
    expect(menu.openItemId()).toBeNull();
  });

  it('stays open for a click inside .copy-command and closes for one outside', () => {
    const { menu, open } = setup(vi.fn(() => new Subject()));
    open();
    const wrapper = document.createElement('div');
    wrapper.className = 'copy-command';
    const inside = wrapper.appendChild(document.createElement('span'));
    expect(isInsideCommandMenu(inside)).toBe(true);
    menu.closeOnOutsideClick(inside);
    expect(menu.openItemId()).toBe(10);
    menu.closeOnOutsideClick(document.body);
    expect(menu.openItemId()).toBeNull();
  });

  it('leaves the state alone when closeIfOpen finds nothing open', () => {
    const { menu } = setup();
    menu.style.set({ top: '1px' });
    menu.closeIfOpen();
    expect(menu.style()).toEqual({ top: '1px' });
  });

  describe('with a clipboard that takes a pending text', () => {
    let settle: { resolve: () => void; reject: () => void };
    let text: Promise<string>;

    beforeEach(() => {
      vi.stubGlobal(
        'ClipboardItem',
        class {
          constructor(items: Record<string, Promise<string>>) {
            text = items['text/plain'];
            void text.catch(() => {});
          }
        },
      );
      const write = () => new Promise<void>((resolve, reject) => (settle = { resolve, reject }));
      vi.stubGlobal('navigator', { clipboard: { write } });
    });
    afterEach(() => vi.unstubAllGlobals());

    const flush = () => new Promise((resolve) => setTimeout(resolve));

    const listOf = (...templates: string[]) =>
      vi.fn(() => of({ templates: templates.map((t, id) => ({ id, name: t, template: t })) }));

    it('writes the only template, resolved for the card', async () => {
      const { open } = setup(listOf('review {{url}}'));
      open();
      await expect(text).resolves.toBe('review https://example.test/items/5?project=1');
    });

    it.each([[[]], [['a', 'b']]])('rejects the write for the templates %j', async (templates) => {
      const { open } = setup(listOf(...templates));
      open();
      await expect(text).rejects.toThrow('not-single');
    });

    it('opens the menu when the write fails', async () => {
      const { menu, open } = setup();
      open();
      settle.reject();
      await flush();
      expect(menu.openItemId()).toBe(10);
      expect(menu.templates()).toEqual(two);
    });

    it('does not open for a write that fails after close', async () => {
      const { menu, open } = setup();
      open();
      menu.close();
      settle.reject();
      await flush();
      expect(menu.openItemId()).toBeNull();
    });

    it('does not announce a write that succeeds after close', async () => {
      const { menu, open, announce } = setup();
      open();
      menu.close();
      settle.resolve();
      await flush();
      expect(announce).not.toHaveBeenCalled();
    });
  });
});

describe('CommandMenuList', () => {
  it('is positioned absolutely unless it is fixed', () => {
    const f: ComponentFixture<CommandMenuList> = TestBed.createComponent(CommandMenuList);
    f.componentRef.setInput('templates', []);
    document.body.appendChild(f.nativeElement);
    f.detectChanges();
    const menu = f.nativeElement.querySelector('.copy-command-menu') as HTMLElement;
    expect(getComputedStyle(menu).position).toBe('absolute');
    f.componentRef.setInput('fixed', true);
    f.detectChanges();
    expect(getComputedStyle(menu).position).toBe('fixed');
    f.nativeElement.remove();
  });
});
