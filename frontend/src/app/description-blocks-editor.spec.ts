import { DescriptionRichText } from './description-rich-text';
import { By } from '@angular/platform-browser';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Observable, of, Subject, throwError } from 'rxjs';
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { Api, ItemAttachment } from './api';
import { DescriptionBlocksEditor } from './description-blocks-editor';
import { DESCRIPTION_MAX_LEN } from './description-blocks';

const apiStub = {
  uploadAttachment: vi.fn(() =>
    of({
      id: 9,
      itemId: 1,
      field: 'description',
      contentType: 'image/png',
      byteSize: 10,
      originalName: 'shot.png',
      createdAt: '',
    }),
  ),
  deleteAttachment: vi.fn(() => of(undefined)),
  listAttachments: vi.fn((): Observable<ItemAttachment[]> => of([])),
  linkPreviews: vi.fn(() => of({ previews: {} })),
};

@Component({
  imports: [DescriptionBlocksEditor],
  template: `
    <app-description-blocks-editor
      [value]="value"
      [disabled]="disabled"
      (textChange)="onText($event)"
      (compositionChange)="onComp($event)"
      (linkRequest)="onLink($event)"
    />
  `,
})
class Host {
  value = 'hello';
  disabled = false;
  texts: string[] = [];
  comps: boolean[] = [];
  links: { blockIndex: number; start: number; end: number; selectedText: string }[] = [];
  onText(t: string) {
    this.texts.push(t);
    this.value = t;
  }
  onComp(v: boolean) {
    this.comps.push(v);
  }
  onLink(v: { blockIndex: number; start: number; end: number; selectedText: string }) {
    this.links.push(v);
  }
}

describe('DescriptionBlocksEditor', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [Host],
      providers: [{ provide: Api, useValue: apiStub }],
    });
  });
  afterEach(() => {
    TestBed.resetTestingModule();
  });

  const mount = (value = 'hello') => {
    const f = TestBed.createComponent(Host);
    f.componentInstance.value = value;
    f.detectChanges();
    const editor = f.debugElement.children[0].componentInstance as DescriptionBlocksEditor;
    return { f, host: f.componentInstance, editor };
  };

  const areas = (f: ReturnType<typeof mount>['f']) =>
    f.nativeElement.querySelectorAll('textarea.block-input') as NodeListOf<HTMLTextAreaElement>;

  const gaps = (f: ReturnType<typeof mount>['f']) =>
    f.nativeElement.querySelectorAll('.block-gap') as NodeListOf<HTMLElement>;

  it('previews item references and passes the project to the preview', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', '#3 を参照');
    f.componentRef.setInput('itemNumber', 1);
    f.componentRef.setInput('projectId', 2);
    f.detectChanges();
    const preview = f.debugElement.query(By.directive(DescriptionRichText));
    expect(preview.componentInstance.projectId()).toBe(2);
  });

  it('does not set placeholder on empty description blocks', () => {
    const { f } = mount('');
    const list = [...areas(f)];
    expect(list.length).toBe(1);
    expect(list[0]!.getAttribute('placeholder')).toBeNull();
    expect(list[0]!.getAttribute('aria-label')).toBe('説明ブロック 1');
  });

  it('shows each block text on initial render', async () => {
    const { f } = mount('alpha\nbeta');
    await f.whenStable();
    f.detectChanges();
    const list = [...areas(f)];
    expect(list.map((el) => el.value)).toEqual(['alpha', 'beta']);
  });

  it('keeps a mid-string caret after the same value is re-bound', async () => {
    const { f, host } = mount('abcdef');
    await f.whenStable();
    f.detectChanges();
    const area = areas(f)[0]!;
    area.focus();
    area.setSelectionRange(3, 3);
    host.value = 'abcdef';
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(areas(f)[0]!.selectionStart).toBe(3);
    expect(areas(f)[0]!.selectionEnd).toBe(3);
  });

  it('keeps a mid-string caret across noise change detection', async () => {
    const { f, editor } = mount('abcdef');
    await f.whenStable();
    f.detectChanges();
    const area = areas(f)[0]!;
    area.focus();
    area.setSelectionRange(2, 2);
    editor.attachments.set([
      {
        id: 1,
        itemId: 1,
        field: 'description',
        contentType: 'image/png',
        byteSize: 1,
        originalName: 'n.png',
        createdAt: '',
      },
    ]);
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(areas(f)[0]!.selectionStart).toBe(2);
  });

  it('inserts at a mid-string caret without jumping to the end', async () => {
    const { f, host } = mount('abcdef');
    await f.whenStable();
    f.detectChanges();
    const area = areas(f)[0]!;
    area.focus();
    area.setSelectionRange(3, 3);
    area.value = 'abcXdef';
    area.setSelectionRange(4, 4);
    area.dispatchEvent(new Event('input', { bubbles: true }));
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('abcXdef');
    expect(areas(f)[0]!.selectionStart).toBe(4);
  });

  it('defers external value while composing and applies after compositionend', async () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'hello');
    f.detectChanges();
    await f.whenStable();
    const editor = f.componentInstance;
    editor.onComposition(true);
    f.componentRef.setInput('value', 'from-server');
    f.detectChanges();
    expect(editor.blocks()).toEqual(['hello']);
    editor.onComposition(false);
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(editor.blocks()).toEqual(['from-server']);
    const area = f.nativeElement.querySelector('textarea.block-input') as HTMLTextAreaElement;
    expect(area.value).toBe('from-server');
  });

  it('applies the new card value immediately when itemNumber changes mid-composition', async () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'old-card');
    f.componentRef.setInput('itemNumber', 1);
    f.detectChanges();
    await f.whenStable();
    const editor = f.componentInstance;
    editor.onComposition(true);
    f.componentRef.setInput('value', 'new-card');
    f.componentRef.setInput('itemNumber', 2);
    f.detectChanges();
    await f.whenStable();
    f.detectChanges();
    expect(editor.blocks()).toEqual(['new-card']);
    const area = f.nativeElement.querySelector('textarea.block-input') as HTMLTextAreaElement;
    expect(area.value).toBe('new-card');
  });

  it('does not set placeholder on empty trailing blocks', () => {
    const { f } = mount('a\n');
    const list = [...areas(f)];
    expect(list.length).toBe(2);
    for (const [i, el] of list.entries()) {
      expect(el.getAttribute('placeholder')).toBeNull();
      expect(el.getAttribute('aria-label')).toBe(`説明ブロック ${i + 1}`);
    }
  });

  it('splits on Enter and emits text before focus moves', () => {
    const { f, host, editor } = mount('hello');
    const area = areas(f)[0]!;
    area.setSelectionRange(2, 2);
    const before = host.texts.length;
    area.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
    );
    f.detectChanges();
    expect(host.texts.length).toBeGreaterThan(before);
    expect(host.texts.at(-1)).toBe('he\nllo');
    expect(editor.blocks()).toEqual(['he', 'llo']);
    expect(areas(f).length).toBe(2);
  });

  it('does not split while isComposing', () => {
    const { f, host } = mount('hello');
    const area = areas(f)[0]!;
    area.setSelectionRange(2, 2);
    area.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Enter',
        bubbles: true,
        cancelable: true,
        isComposing: true,
      } as KeyboardEventInit),
    );
    f.detectChanges();
    expect(host.texts).toEqual([]);
    expect(areas(f).length).toBe(1);
  });

  it('does not split when keyCode is 229', () => {
    const { f, host } = mount('hello');
    const area = areas(f)[0]!;
    area.setSelectionRange(2, 2);
    const ev = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true });
    Object.defineProperty(ev, 'keyCode', { get: () => 229 });
    area.dispatchEvent(ev);
    f.detectChanges();
    expect(host.texts).toEqual([]);
    expect(areas(f).length).toBe(1);
  });

  it('does not split on Enter while the editor is composing', () => {
    const { f, host, editor } = mount('a\nb');
    const second = areas(f)[1]!;
    second.dispatchEvent(new Event('compositionstart', { bubbles: true }));
    second.setSelectionRange(0, 0);
    const event = new KeyboardEvent('keydown', {
      key: 'Enter',
      bubbles: true,
      cancelable: true,
    });
    second.dispatchEvent(event);
    f.detectChanges();
    expect(event.defaultPrevented).toBe(false);
    expect(editor.blocks()).toEqual(['a', 'b']);
    expect(host.texts).toEqual([]);
  });

  it('keeps IME deletion intact until compositionend, then deletes the trailing block', () => {
    const { f, host, editor } = mount('a\nb');
    const second = areas(f)[1]!;
    second.dispatchEvent(new Event('compositionstart', { bubbles: true }));
    second.value = '';
    second.dispatchEvent(new Event('input', { bubbles: true }));
    second.setSelectionRange(0, 0);

    const composingBackspace = new KeyboardEvent('keydown', {
      key: 'Backspace',
      bubbles: true,
      cancelable: true,
    });
    second.dispatchEvent(composingBackspace);
    f.detectChanges();
    expect(composingBackspace.defaultPrevented).toBe(false);
    expect(editor.blocks()).toEqual(['a', 'b']);
    expect(host.texts).toEqual([]);

    second.dispatchEvent(new Event('compositionend', { bubbles: true }));
    f.detectChanges();
    expect(editor.blocks()).toEqual(['a', '']);
    expect(host.texts.at(-1)).toBe('a\n');

    const committed = areas(f)[1]!;
    committed.dispatchEvent(new Event('input', { bubbles: true }));
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('a\n');

    committed.setSelectionRange(0, 0);
    committed.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true, cancelable: true }),
    );
    f.detectChanges();
    expect(editor.blocks()).toEqual(['a']);
    expect(host.texts.at(-1)).toBe('a');

    const reloaded = mount(host.texts.at(-1));
    expect(reloaded.editor.blocks()).toEqual(['a']);
    expect([...areas(reloaded.f)].map((area) => area.value)).toEqual(['a']);
  });

  it.each([
    ['isComposing', { isComposing: true }],
    ['keyCode 229', {}],
  ])('does not merge on Backspace during IME %s', (_label, init) => {
    const { f, host, editor } = mount('a\n');
    const trailing = areas(f)[1]!;
    trailing.setSelectionRange(0, 0);
    const event = new KeyboardEvent('keydown', {
      key: 'Backspace',
      bubbles: true,
      cancelable: true,
      ...init,
    } as KeyboardEventInit);
    if (_label === 'keyCode 229') {
      Object.defineProperty(event, 'keyCode', { get: () => 229 });
    }
    trailing.dispatchEvent(event);
    f.detectChanges();
    expect(event.defaultPrevented).toBe(false);
    expect(editor.blocks()).toEqual(['a', '']);
    expect(host.texts).toEqual([]);
  });

  it('deletes consecutive trailing empty blocks one at a time', () => {
    const { f, host, editor } = mount('a\n\n');
    let trailing = areas(f)[2]!;
    trailing.setSelectionRange(0, 0);
    trailing.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true, cancelable: true }),
    );
    f.detectChanges();
    expect(editor.blocks()).toEqual(['a', '']);
    expect(host.texts.at(-1)).toBe('a\n');

    trailing = areas(f)[1]!;
    trailing.setSelectionRange(0, 0);
    trailing.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true, cancelable: true }),
    );
    f.detectChanges();
    expect(editor.blocks()).toEqual(['a']);
    expect(host.texts.at(-1)).toBe('a');
  });

  it('merges with previous on Backspace at start', () => {
    const { f, host } = mount('ab\ncd');
    f.detectChanges();
    const second = areas(f)[1]!;
    second.focus();
    second.setSelectionRange(0, 0);
    second.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true, cancelable: true }),
    );
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('abcd');
    expect(areas(f).length).toBe(1);
  });

  it('emits textChange on Enter without relying on blur', () => {
    const { f, host } = mount('xy');
    const blur = vi.fn();
    const area = areas(f)[0]!;
    area.addEventListener('blur', blur);
    area.setSelectionRange(1, 1);
    area.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
    );
    expect(host.texts.at(-1)).toBe('x\ny');
    // blur may or may not fire; assertion is that text already changed
    expect(host.texts.length).toBe(1);
  });

  it('normalizes pasted newlines into multiple blocks', () => {
    const { f, host } = mount('a');
    const area = areas(f)[0]!;
    area.value = 'a\nb';
    area.dispatchEvent(new Event('input', { bubbles: true }));
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('a\nb');
    expect(areas(f).length).toBe(2);
  });

  it('rejects input that would exceed max length and keeps blocks', () => {
    const { f, host, editor } = mount('ok');
    const area = areas(f)[0]!;
    area.value = 'x'.repeat(DESCRIPTION_MAX_LEN + 1);
    area.dispatchEvent(new Event('input', { bubbles: true }));
    f.detectChanges();
    expect(editor.lengthError()).toContain('10000');
    expect(editor.blocks()).toEqual(['ok']);
    expect(host.texts).toEqual([]);
  });

  it('re-parses when value input switches to another card text', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'one');
    f.detectChanges();
    f.componentRef.setInput('value', 'two\nthree');
    f.detectChanges();
    expect(f.componentInstance.blocks()).toEqual(['two', 'three']);
  });

  it('still re-parses after a no-op compositionend emit', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'one');
    f.detectChanges();
    f.componentInstance.onComposition(true);
    f.componentInstance.onComposition(false);
    f.componentRef.setInput('value', 'two');
    f.detectChanges();
    expect(f.componentInstance.blocks()).toEqual(['two']);
  });

  it('does not skip a different external value after syncFromSerialized', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'one');
    f.detectChanges();
    f.componentInstance.syncFromSerialized('one');
    f.componentRef.setInput('value', 'other');
    f.detectChanges();
    expect(f.componentInstance.blocks()).toEqual(['other']);
  });

  it('schedules resize after loading blocks so overflow:hidden does not leave height unset', async () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'hello world');
    f.detectChanges();
    await new Promise((r) => setTimeout(r, 0));
    f.detectChanges();
    const area = f.nativeElement.querySelector('textarea.block-input') as HTMLTextAreaElement;
    expect(area.style.height).toMatch(/px$/);
  });

  it('opens insert menu from leading and trailing gaps', () => {
    const { f, editor } = mount('a\nb');
    expect(gaps(f).length).toBe(3);
    gaps(f)[0]!.click();
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBe(0);
    expect(f.nativeElement.querySelector('[role="menu"]')).toBeTruthy();
    expect(f.nativeElement.querySelectorAll('[role="menuitem"]').length).toBe(2);
    gaps(f)[2]!.click();
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBe(2);
  });

  it('inserts empty text block from menu and focuses it', async () => {
    const { f, host, editor } = mount('a\nb');
    gaps(f)[1]!.click();
    f.detectChanges();
    const textBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el: Element) => el.textContent?.trim() === 'テキスト',
    ) as HTMLButtonElement;
    textBtn.click();
    f.detectChanges();
    await new Promise((r) => setTimeout(r, 0));
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('a\n\nb');
    expect(editor.blocks()).toEqual(['a', '', 'b']);
    expect(editor.insertMenuIndex()).toBeNull();
    const focused = areas(f)[1]!;
    expect(document.activeElement).toBe(focused);
    expect(focused.selectionStart).toBe(0);
  });

  it('closes insert menu when Enter splits while menu is open', () => {
    const { f, editor } = mount('hello');
    gaps(f)[0]!.click();
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBe(0);
    const area = areas(f)[0]!;
    area.focus();
    area.setSelectionRange(2, 2);
    area.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }),
    );
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBeNull();
    expect(editor.blocks()).toEqual(['he', 'llo']);
  });

  it('allows inserting empty blocks twice in a row', () => {
    const { f, host } = mount('a');
    gaps(f)[1]!.click();
    f.detectChanges();
    (f.nativeElement.querySelector('[role="menuitem"]') as HTMLButtonElement).click();
    f.detectChanges();
    gaps(f)[gaps(f).length - 1]!.click();
    f.detectChanges();
    (f.nativeElement.querySelector('[role="menuitem"]') as HTMLButtonElement).click();
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('a\n\n');
  });

  it('emits linkRequest after inserting empty block from menu', () => {
    const { f, host } = mount('hello');
    gaps(f)[0]!.click();
    f.detectChanges();
    const linkBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el: Element) => el.textContent?.trim() === 'リンク',
    ) as HTMLButtonElement;
    linkBtn.click();
    f.detectChanges();
    expect(host.texts.at(-1)).toBe('\nhello');
    expect(host.links.at(-1)).toEqual({
      blockIndex: 0,
      start: 0,
      end: 0,
      selectedText: '',
    });
  });

  it('shows length error and skips linkRequest when insert would exceed max', () => {
    const { f, host, editor } = mount('x'.repeat(DESCRIPTION_MAX_LEN));
    gaps(f)[1]!.click();
    f.detectChanges();
    const linkBtn = [...f.nativeElement.querySelectorAll('[role="menuitem"]')].find(
      (el: Element) => el.textContent?.trim() === 'リンク',
    ) as HTMLButtonElement;
    linkBtn.click();
    f.detectChanges();
    expect(editor.lengthError()).toContain('10000');
    expect(host.links).toEqual([]);
    expect(host.texts).toEqual([]);
  });

  it('does not open insert menu when disabled', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'hello');
    f.componentRef.setInput('disabled', true);
    f.detectChanges();
    f.nativeElement.querySelector('.block-gap')!.click();
    f.detectChanges();
    expect(f.componentInstance.insertMenuIndex()).toBeNull();
  });

  it('closes insert menu on Escape and outside click', () => {
    const { f, editor } = mount('hello');
    gaps(f)[0]!.click();
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBe(0);
    f.nativeElement
      .querySelector('.blocks-editor')!
      .dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBeNull();
    gaps(f)[0]!.click();
    f.detectChanges();
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    f.detectChanges();
    expect(editor.insertMenuIndex()).toBeNull();
  });

  it('closes insert menu when value is replaced externally', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'one');
    f.detectChanges();
    f.componentInstance.openInsertMenu(0);
    f.detectChanges();
    expect(f.componentInstance.insertMenuIndex()).toBe(0);
    f.componentRef.setInput('value', 'two');
    f.detectChanges();
    expect(f.componentInstance.insertMenuIndex()).toBeNull();
  });

  it('inserts markup only after successful upload', async () => {
    apiStub.uploadAttachment.mockReturnValueOnce(
      of({
        id: 9,
        itemId: 1,
        field: 'description',
        contentType: 'image/png',
        byteSize: 10,
        originalName: 'shot.png',
        createdAt: '',
      }),
    );
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'hello');
    f.componentRef.setInput('itemNumber', 3);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    const before = f.componentInstance.blocks()[0];
    const file = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'shot.png', {
      type: 'image/png',
    });
    Object.defineProperty(file, 'size', { value: 4 });
    await f.componentInstance.uploadImages([file]);
    f.detectChanges();
    expect(apiStub.uploadAttachment).toHaveBeenCalled();
    expect(f.componentInstance.blocks()[0]).toContain('/attachments/9/content');
    expect(f.componentInstance.blocks()[0]).not.toBe(before);
  });

  it('does not change body when upload fails', async () => {
    apiStub.uploadAttachment.mockReturnValueOnce(throwError(() => new Error('fail')));
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'hello');
    f.componentRef.setInput('itemNumber', 3);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    const before = f.componentInstance.blocks()[0];
    const file = new File([new Uint8Array([1, 2, 3])], 'shot.png', { type: 'image/png' });
    Object.defineProperty(file, 'size', { value: 3 });
    await f.componentInstance.uploadImages([file]);
    f.detectChanges();
    expect(f.componentInstance.blocks()[0]).toBe(before);
    expect(f.componentInstance.imageError()).toContain('アップロード');
  });

  it('opens delete confirm and calls API only after confirm', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'hello');
    f.componentRef.setInput('itemNumber', 3);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    f.componentInstance.requestDeleteImage(4);
    f.detectChanges();
    expect(f.componentInstance.confirmDeleteId()).toBe(4);
    expect(f.nativeElement.querySelector('.form-actions')).not.toBeNull();
    expect(f.nativeElement.querySelector('.danger-button')).not.toBeNull();
    expect(apiStub.deleteAttachment).not.toHaveBeenCalled();
    f.componentInstance.confirmDeleteImage();
    f.detectChanges();
    expect(apiStub.deleteAttachment).toHaveBeenCalledWith(3, 4, undefined);
  });

  it('hides rich preview for plain text so it does not look like a second block', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'サーバー側で保持をして、動作できるようにする。');
    f.componentRef.setInput('itemNumber', 140);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    expect(f.componentInstance.hasRichContent()).toBe(false);
    expect(f.nativeElement.querySelector('.blocks-preview')).toBeNull();
    expect(f.nativeElement.querySelectorAll('textarea.block-input').length).toBe(1);
  });

  it('shows rich preview when text has a link', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', 'see [docs](https://example.com)');
    f.componentRef.setInput('itemNumber', 140);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    expect(f.componentInstance.hasRichContent()).toBe(true);
    expect(f.nativeElement.querySelector('.blocks-preview')).not.toBeNull();
  });

  it('shows rich preview when text has a same-item attachment image', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput(
      'value',
      '![shot](/api/items/by-number/140/attachments/9/content)',
    );
    f.componentRef.setInput('itemNumber', 140);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    expect(f.componentInstance.hasRichContent()).toBe(true);
    expect(f.nativeElement.querySelector('.blocks-preview')).not.toBeNull();
  });

  it('rewrites image display size via rich-text size button (L-060 wiring)', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    const markup = '![shot](/api/items/by-number/140/attachments/9/content)';
    f.componentRef.setInput('value', markup);
    f.componentRef.setInput('itemNumber', 140);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    const spy = vi.fn();
    f.componentInstance.textChange.subscribe(spy);
    const btn = f.nativeElement.querySelector(
      'app-description-rich-text button[aria-label="大"]',
    ) as HTMLButtonElement;
    expect(btn).toBeTruthy();
    btn.click();
    f.detectChanges();
    expect(spy).toHaveBeenCalledWith(
      '![shot](/api/items/by-number/140/attachments/9/content "lg")',
    );
  });

  it('shows rich preview when text has a same-item file attachment link', () => {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput(
      'value',
      '[doc.pdf](/api/items/by-number/140/attachments/9/content)',
    );
    f.componentRef.setInput('itemNumber', 140);
    f.componentRef.setInput('attachmentField', 'description');
    f.detectChanges();
    expect(f.componentInstance.hasRichContent()).toBe(true);
    expect(f.nativeElement.querySelector('.blocks-preview')).not.toBeNull();
  });

  function mountPreview(value: string, itemNumber: number, field: 'description' | 'solution') {
    const f = TestBed.createComponent(DescriptionBlocksEditor);
    f.componentRef.setInput('value', value);
    f.componentRef.setInput('itemNumber', itemNumber);
    f.componentRef.setInput('attachmentField', field);
    f.detectChanges();
    return f;
  }

  const shot: ItemAttachment = {
    id: 12, itemId: 2, originalName: 'chat-image-3.png', contentType: 'image/png',
    field: 'description', byteSize: 20, createdAt: '',
  };

  it('previews only unreferenced description images with a project-scoped full-size link', () => {
    const f = mountPreview('本文', 354, 'description');
    apiStub.listAttachments.mockReturnValueOnce(of([
      shot,
      { ...shot, id: 13, field: 'comment' },
      { ...shot, id: 14, field: 'solution' },
      { ...shot, id: 15, contentType: 'application/pdf' },
    ]));
    f.componentRef.setInput('projectId', 7);
    f.detectChanges();
    const path = '/api/items/by-number/354/attachments/12/content';
    const list = f.nativeElement.querySelector('.attachment-list') as HTMLElement;
    expect(list.querySelectorAll('img')).toHaveLength(1);
    expect(list.querySelector('img')?.getAttribute('src')).toBe(path + '?projectId=7');
    expect(list.querySelector('a')?.getAttribute('href')).toBe(path + '?projectId=7');
    f.componentRef.setInput('value', '本文\n![image](' + path + ')');
    f.detectChanges();
    expect(list.querySelector('img')).toBeNull();
    expect(f.nativeElement.querySelectorAll('img')).toHaveLength(1);
    f.componentRef.setInput('value', '');
    f.componentRef.setInput('attachmentField', 'solution');
    f.detectChanges();
    expect(f.nativeElement.querySelector('.attachment-list img')).toBeNull();
  });

  it('clears old previews and cancels pending attachment reads on switch and destroy', () => {
    const pending = new Subject<ItemAttachment[]>();
    const next = new Subject<ItemAttachment[]>();
    apiStub.listAttachments.mockReturnValueOnce(of([shot]))
      .mockReturnValueOnce(pending).mockReturnValueOnce(next);
    const f = mountPreview('', 354, 'description');
    f.componentRef.setInput('projectId', 7);
    f.detectChanges();
    expect(f.componentInstance.attachments()).toEqual([]);
    expect(pending.observed).toBe(true);
    f.componentRef.setInput('itemNumber', 355);
    f.detectChanges();
    expect(pending.observed).toBe(false);
    expect(next.observed).toBe(true);
    f.destroy();
    expect(next.observed).toBe(false);
  });

  it('shows the text, the screenshot and its controls once, without the raw markdown', () => {
    const text = '説明文\n\n![image.png](/api/items/by-number/354/attachments/12/content)';
    const f = mountPreview(text, 354, 'description');
    expect(f.nativeElement.querySelector('.block-input')).toBeNull();
    const preview = f.nativeElement.querySelector('.blocks-preview') as HTMLElement;
    expect(preview.textContent).toContain('説明文');
    expect(preview.querySelectorAll('img')).toHaveLength(1);
    expect(preview.querySelectorAll('.rich-image-size-btn')).toHaveLength(3);
    preview.querySelector<HTMLButtonElement>('.rich-image-delete')!.click();
    expect(f.componentInstance.confirmDeleteId()).toBe(12);
  });

  it('keeps the full text of solutions with images', () => {
    const text = '解決策\n![image.png](/api/items/by-number/354/attachments/12/content)';
    const f = mountPreview(text, 354, 'solution');
    expect(f.nativeElement.querySelector('.blocks-preview').textContent).toContain('解決策');
  });

  it('shows rich preview with block syntax for description-only markup', () => {
    const f = mountPreview('# 見出し\n- [x] 済み', 140, 'description');
    const preview = f.nativeElement.querySelector('.blocks-preview') as HTMLElement;
    expect(preview).not.toBeNull();
    expect(preview.querySelector('h2')!.textContent!.trim()).toBe('見出し');
    expect(preview.querySelector('input[type="checkbox"]')).not.toBeNull();
  });

  it('keeps block markup as plain text for solutions', () => {
    const f = mountPreview('# 見出し', 140, 'solution');
    expect(f.nativeElement.querySelector('.blocks-preview')).toBeNull();
    const linked = mountPreview('# 見出し [l](https://example.com)', 140, 'solution');
    const preview = linked.nativeElement.querySelector('.blocks-preview .rich-text') as HTMLElement;
    expect(preview.querySelector('h2')).toBeNull();
    expect(preview.textContent).toContain('# 見出し');
  });

  it('hides rich preview for block markup without an item number', () => {
    const f = mountPreview('# 見出し', 0, 'description');
    expect(f.nativeElement.querySelector('.blocks-preview')).toBeNull();
  });

  describe('switching between the rendered body and the textareas', () => {
    const LINKED = '# 見出し\n[docs](https://example.com)';
    type Fixture = ReturnType<typeof mountPreview>;
    const inputs = (f: Fixture) => [
      ...(f.nativeElement as HTMLElement).querySelectorAll<HTMLTextAreaElement>('.block-input'),
    ];
    const rendered = (f: Fixture) =>
      (f.nativeElement as HTMLElement).querySelector<HTMLElement>('.blocks-preview');
    const button = (f: Fixture, label: string) =>
      [...(f.nativeElement as HTMLElement).querySelectorAll('button')].find(
        (el) => el.textContent!.trim() === label,
      );
    const settle = async (f: Fixture) => {
      f.detectChanges();
      await f.whenStable();
      await new Promise((resolve) => setTimeout(resolve));
      f.detectChanges();
      await f.whenStable();
    };
    /** Echo textChange back into `value`, as the parent screens do. */
    const mountEchoed = (value: string, field: 'description' | 'solution' = 'description') => {
      const f = mountPreview(value, 140, field);
      f.componentInstance.textChange.subscribe((text) => f.componentRef.setInput('value', text));
      return f;
    };
    const mountEditing = async (value = LINKED) => {
      const f = mountEchoed(value);
      button(f, '編集')!.click();
      await settle(f);
      return f;
    };
    const type = (el: HTMLTextAreaElement, value: string) => {
      el.value = value;
      el.dispatchEvent(new Event('input', { bubbles: true }));
    };
    const expectRenderedOnly = (f: Fixture) => {
      expect(rendered(f)).not.toBeNull();
      expect(inputs(f)).toHaveLength(0);
    };
    const expectInputsOnly = (f: Fixture) => {
      expect(rendered(f)).toBeNull();
      expect(inputs(f).length).toBeGreaterThan(0);
    };

    it.each([
      ['description', LINKED, '見出し'],
      ['solution', '本文 [docs](https://example.com)', '本文'],
    ] as const)('shows only the rendered %s until editing starts', (field, value, text) => {
      const f = mountPreview(value, 140, field);
      expectRenderedOnly(f);
      expect(rendered(f)!.textContent).toContain(text);
      expect(button(f, '編集')).toBeDefined();
      expect(button(f, 'リンク')).toBeUndefined();
    });

    it('starts editing from the button, with the raw text and focus', async () => {
      const f = await mountEditing();
      expectInputsOnly(f);
      expect(inputs(f).map((el) => el.value)).toEqual(LINKED.split('\n'));
      expect(document.activeElement).toBe(inputs(f)[0]);
      expect(inputs(f)[0]!.selectionStart).toBe('# 見出し'.length);
      expect(button(f, '編集')).toBeUndefined();
      expect(button(f, 'リンク')).toBeDefined();
    });

    it('starts editing from a click on the rendered text', async () => {
      const f = mountEchoed(LINKED);
      rendered(f)!.querySelector('h2')!.click();
      await settle(f);
      expectInputsOnly(f);
    });

    it('keeps the rendered body when a control in it is clicked', async () => {
      const at = '/api/items/by-number/140/attachments';
      const f = mountEchoed(
        `[docs](https://example.com)\n![a](${at}/1/content)\n![b](${at}/2/content "video")`,
      );
      for (const selector of ['a', 'img', 'video', 'button', 'dialog']) {
        const el = rendered(f)!.querySelector(selector)!;
        el.addEventListener('click', (event) => event.preventDefault());
        el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 2 }));
        await settle(f);
        expectRenderedOnly(f);
      }
    });

    it('keeps the rendered body while text is selected', async () => {
      const f = mountEchoed(LINKED);
      const heading = rendered(f)!.querySelector('h2')!;
      document.getSelection()!.selectAllChildren(heading);
      heading.click();
      await settle(f);
      document.getSelection()!.removeAllRanges();
      expectRenderedOnly(f);
    });

    it('does not edit while disabled', async () => {
      const f = mountEchoed(LINKED);
      f.componentRef.setInput('disabled', true);
      f.detectChanges();
      expect(button(f, '編集')!.disabled).toBe(true);
      rendered(f)!.querySelector('h2')!.click();
      await settle(f);
      expectRenderedOnly(f);
    });

    it('returns to the rendered body when focus leaves, emitting blurLeave once', async () => {
      const f = await mountEditing();
      const left = vi.fn();
      f.componentInstance.blurLeave.subscribe(left);
      type(inputs(f)[0]!, '# 新しい見出し');
      inputs(f)[0]!.blur();
      await settle(f);
      expectRenderedOnly(f);
      expect(rendered(f)!.querySelector('h2')!.textContent!.trim()).toBe('新しい見出し');
      expect(left).toHaveBeenCalledTimes(1);
    });

    it('keeps the textareas when a plain body gains markup while typing', async () => {
      const f = mountEchoed('本文');
      inputs(f)[0]!.focus();
      type(inputs(f)[0]!, '# 本文');
      await settle(f);
      expectInputsOnly(f);
    });

    it('keeps editing when Enter splits and Backspace merges blocks', async () => {
      const f = await mountEditing();
      f.componentInstance.onKeydown(0, {
        key: 'Enter',
        target: inputs(f)[0],
        preventDefault: () => undefined,
      } as unknown as KeyboardEvent);
      await settle(f);
      expect(document.activeElement).toBe(inputs(f)[1]);
      f.componentInstance.onKeydown(1, {
        key: 'Backspace',
        target: inputs(f)[1],
        preventDefault: () => undefined,
      } as unknown as KeyboardEvent);
      await settle(f);
      expectInputsOnly(f);
      expect(document.activeElement).toBe(inputs(f)[0]);
    });

    it.each([
      ['itemNumber', 141],
      ['projectId', 9],
    ])('returns to the rendered body when %s changes', async (name, value) => {
      const f = await mountEditing();
      f.componentRef.setInput(name, value);
      await settle(f);
      expectRenderedOnly(f);
    });

    it('stays rendered after disabled is lifted', async () => {
      const f = await mountEditing();
      f.componentRef.setInput('disabled', true);
      await settle(f);
      expectRenderedOnly(f);
      f.componentRef.setInput('disabled', false);
      await settle(f);
      expectRenderedOnly(f);
    });

    it('keeps the textarea when typing goes on in a plain body after an item switch', async () => {
      const f = mountEchoed('本文\n二行目');
      inputs(f)[1]!.focus();
      f.componentRef.setInput('itemNumber', 141);
      await settle(f);
      type(inputs(f)[1]!, '- 二行目');
      await settle(f);
      expectInputsOnly(f);
      const link = vi.fn();
      f.componentInstance.linkRequest.subscribe(link);
      f.componentInstance.requestLink();
      expect(link).toHaveBeenCalledWith(expect.objectContaining({ blockIndex: 1 }));
    });

    it('keeps the textarea when IME text or a pasted link follows an item switch', async () => {
      const f = mountEchoed('本文');
      const area = inputs(f)[0]!;
      const switchItem = async (itemNumber: number) => {
        f.componentRef.setInput('itemNumber', itemNumber);
        await settle(f);
      };
      area.focus();
      await switchItem(141);
      f.componentInstance.onComposition(true);
      type(area, '本文 #12');
      f.componentInstance.onComposition(false);
      await settle(f);
      expectInputsOnly(f);

      f.componentRef.setInput('value', '本文');
      await settle(f);
      await switchItem(142);
      area.setSelectionRange(0, 2);
      f.componentInstance.onPaste(0, {
        target: area,
        preventDefault: () => undefined,
        clipboardData: { files: [], items: [], types: [], getData: () => 'https://example.com' },
      } as unknown as ClipboardEvent);
      await settle(f);
      expect(f.componentInstance.value()).toContain('](https://example.com');
      expectInputsOnly(f);
    });

    it('keeps editing after an item switch during composition', async () => {
      const f = mountEchoed('本文');
      inputs(f)[0]!.focus();
      f.componentInstance.onComposition(true);
      f.componentRef.setInput('value', '別の本文');
      f.componentRef.setInput('itemNumber', 141);
      await settle(f);
      type(inputs(f)[0]!, '# 別の本文');
      await settle(f);
      f.componentInstance.onKeydown(0, {
        key: 'Enter',
        target: inputs(f)[0],
        preventDefault: () => undefined,
      } as unknown as KeyboardEvent);
      await settle(f);
      expectInputsOnly(f);
    });

    it.each([
      ['disabled', true],
      ['projectId', 9],
    ])('releases the composition when %s changes', async (name, value) => {
      const f = await mountEditing();
      const compositions: boolean[] = [];
      f.componentInstance.compositionChange.subscribe((v) => compositions.push(v));
      f.componentInstance.onComposition(true);
      f.componentRef.setInput('value', '# 外からの更新');
      await settle(f);
      f.componentRef.setInput(name, value);
      await settle(f);
      expect(compositions).toEqual([true, false]);
      expect(f.componentInstance.blocks()).toEqual(['# 外からの更新']);
      expectRenderedOnly(f);
    });

    it.each([
      ['disabled', true],
      ['itemNumber', 141],
      ['projectId', 9],
    ])('drops unconfirmed text of a plain body when %s changes', async (name, value) => {
      const f = mountEchoed('本文');
      inputs(f)[0]!.focus();
      f.componentInstance.onComposition(true);
      inputs(f)[0]!.value = '本文みかくてい';
      f.componentRef.setInput(name, value);
      await settle(f);
      expect(inputs(f)[0]!.value).toBe('本文');
    });

    it('focuses the last block when the last edited one is gone', async () => {
      const f = await mountEditing('# 見出し\n二行目\n三行目');
      inputs(f)[2]!.focus();
      inputs(f)[2]!.blur();
      await settle(f);
      f.componentRef.setInput('value', '# 見出し\n二行目');
      await settle(f);
      button(f, '編集')!.click();
      await settle(f);
      expect(document.activeElement).toBe(inputs(f)[1]);
    });

    it('returns to the rendered body when an outside update removes the focused block', async () => {
      const f = await mountEditing('# 見出し\n二行目');
      inputs(f)[1]!.focus();
      f.componentRef.setInput('value', '# 見出し');
      await settle(f);
      expectRenderedOnly(f);
    });

    it('focuses the block of a link added without touching the textarea first', async () => {
      const f = mountEchoed('本文');
      f.componentRef.setInput('value', '本文[docs](https://example.com)');
      f.componentInstance.syncFromSerialized('本文[docs](https://example.com)');
      f.componentInstance.focusBlock(0, 3);
      await settle(f);
      expectInputsOnly(f);
      expect(document.activeElement).toBe(inputs(f)[0]);
      expect(inputs(f)[0]!.selectionStart).toBe(3);
    });

    describe('when the attach button loses focus silently because it is disabled', () => {
      const upload = async (type: string) => {
        const f = await mountEditing();
        const done = f.componentInstance.uploadImages([new File(['x'], 'a', { type })]);
        const root = f.nativeElement as HTMLElement;
        const swallow = (event: Event) => event.stopImmediatePropagation();
        root.addEventListener('focusout', swallow, { capture: true });
        (document.activeElement as HTMLElement).blur();
        root.removeEventListener('focusout', swallow, { capture: true });
        await done;
        await settle(f);
        return f;
      };

      it('returns to the rendered body after a failed upload', async () => {
        apiStub.uploadAttachment.mockReturnValueOnce(throwError(() => new Error('fail')));
        expectRenderedOnly(await upload('application/pdf'));
      });

      it('returns to the rendered body when no file is accepted', async () => {
        expectRenderedOnly(await upload('application/x-unknown'));
      });

      it('goes on editing after a successful upload', async () => {
        const f = await upload('application/pdf');
        expectInputsOnly(f);
        expect(document.activeElement).toBe(inputs(f)[0]);
      });
    });

    it('returns focus to the last edited block when the delete confirmation closes', async () => {
      const f = await mountEditing();
      inputs(f)[1]!.focus();
      inputs(f)[1]!.setSelectionRange(2, 2);
      f.componentInstance.requestDeleteImage(4);
      f.detectChanges();
      button(f, 'キャンセル')!.focus();
      await settle(f);
      expectInputsOnly(f);
      button(f, 'キャンセル')!.click();
      await settle(f);
      expect(document.activeElement).toBe(inputs(f)[1]);
      expect(inputs(f)[1]!.selectionStart).toBe(2);
    });
  });

  describe('paste and multiple images', () => {
    const png = (name: string, type = 'image/png') => {
      const file = new File([new Uint8Array([1, 2, 3])], name, { type });
      Object.defineProperty(file, 'size', { value: 3 });
      return file;
    };
    const clipboard = (opts: { text?: string; html?: boolean; files?: File[] }) =>
      ({
        getData: (t: string) => (t === 'text/plain' ? (opts.text ?? '') : ''),
        files: opts.files ?? [],
        items: [],
        types: [...(opts.text ? ['text/plain'] : []), ...(opts.html ? ['text/html'] : [])],
      }) as unknown as DataTransfer;
    const paste = (area: HTMLTextAreaElement, data: DataTransfer) => {
      const ev = new Event('paste', { bubbles: true, cancelable: true });
      Object.defineProperty(ev, 'clipboardData', { value: data });
      area.dispatchEvent(ev);
      return ev;
    };
    const attachment = (id: number, originalName: string, contentType = 'image/png') => ({
      id,
      itemId: 1,
      field: 'description',
      contentType,
      byteSize: 3,
      originalName,
      createdAt: '',
    });
    const mountWithImages = (value = 'hello') => {
      const f = TestBed.createComponent(DescriptionBlocksEditor);
      f.componentRef.setInput('value', value);
      f.componentRef.setInput('itemNumber', 3);
      f.componentRef.setInput('attachmentField', 'description');
      f.detectChanges();
      const area = f.nativeElement.querySelector('textarea.block-input') as HTMLTextAreaElement;
      return { f, editor: f.componentInstance, area };
    };
    const settleUploads = async (editor: DescriptionBlocksEditor) => {
      await vi.waitFor(() => {
        expect(editor.imageBusy()).toBe(false);
      });
    };
    const waitForUploadCalls = async (n: number) => {
      await vi.waitFor(() => {
        expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(n);
      });
    };

    beforeEach(() => {
      apiStub.uploadAttachment.mockClear();
    });

    it('uploads a pasted image and inserts it at the caret', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(of(attachment(9, 'image.png')));
      const { editor, area } = mountWithImages('hello');
      area.focus();
      area.setSelectionRange(2, 2);
      const ev = paste(area, clipboard({ files: [png('image.png')] }));
      expect(ev.defaultPrevented).toBe(true);
      await settleUploads(editor);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(1);
      expect(editor.blocks()[0]).toBe(
        'he![image.png](/api/items/by-number/3/attachments/9/content)llo',
      );
      expect(editor.imageError()).toBe('');
    });

    it('uploads several pasted images one by one, in order', async () => {
      const first = new Subject<ReturnType<typeof attachment>>();
      const second = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(first).mockReturnValueOnce(second);
      const { editor, area } = mountWithImages('ab');
      area.focus();
      area.setSelectionRange(1, 1);
      paste(area, clipboard({ files: [png('a.png'), png('b.png')] }));
      await waitForUploadCalls(1);
      expect(editor.imageBusy()).toBe(true);
      first.next(attachment(1, 'a.png'));
      first.complete();
      await waitForUploadCalls(2);
      second.next(attachment(2, 'b.png'));
      second.complete();
      await settleUploads(editor);
      expect(editor.blocks()[0]).toBe(
        'a![a.png](/api/items/by-number/3/attachments/1/content)' +
          '![b.png](/api/items/by-number/3/attachments/2/content)b',
      );
    });

    it('keeps the images added before a failure and reports how many were added', async () => {
      apiStub.uploadAttachment
        .mockReturnValueOnce(of(attachment(1, 'a.png')))
        .mockReturnValueOnce(throwError(() => new Error('fail')));
      const { editor } = mountWithImages('');
      await editor.uploadImages([png('a.png'), png('b.png'), png('c.png')]);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(2);
      expect(editor.blocks()[0]).toBe('![a.png](/api/items/by-number/3/attachments/1/content)');
      expect(editor.imageError()).toContain('3件中1件');
      expect(editor.imageBusy()).toBe(false);
    });

    it('skips files that are not allowed and says so', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(of(attachment(1, 'a.png')));
      const { editor } = mountWithImages('');
      await editor.uploadImages([png('a.html', 'text/html'), png('a.png')]);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(1);
      expect(editor.blocks()[0]).toContain('/attachments/1/content');
      expect(editor.imageError()).toContain('JPEG');
    });

    it('inserts file markup for a successful PDF upload', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(
        of(attachment(9, 'doc.pdf', 'application/pdf')),
      );
      const { editor } = mountWithImages('');
      await editor.uploadImages([png('doc.pdf', 'application/pdf')]);
      expect(editor.blocks()[0]).toBe(
        '[doc.pdf](/api/items/by-number/3/attachments/9/content)',
      );
    });

    it('pastes a PDF into file markup', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(
        of(attachment(9, 'doc.pdf', 'application/pdf')),
      );
      const { editor, area } = mountWithImages('hello');
      const ev = paste(area, clipboard({ files: [png('doc.pdf', 'application/pdf')] }));
      expect(ev.defaultPrevented).toBe(true);
      await settleUploads(editor);
      expect(editor.blocks()[0]).toContain('[doc.pdf](/api/items/by-number/3/attachments/9/content)');
    });

    it('does not change the body when an allowed PDF upload fails', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(throwError(() => new Error('fail')));
      const { editor } = mountWithImages('hello');
      await editor.uploadImages([png('doc.pdf', 'application/pdf')]);
      expect(editor.blocks()).toEqual(['hello']);
      expect(editor.imageError()).toContain('失敗');
    });

    it('uploads nothing when no pasted file is allowed', async () => {
      const { editor, area } = mountWithImages('hello');
      const ev = paste(area, clipboard({ files: [png('a.html', 'text/html')] }));
      expect(ev.defaultPrevented).toBe(true);
      await settleUploads(editor);
      expect(apiStub.uploadAttachment).not.toHaveBeenCalled();
      expect(editor.imageError()).toContain('JPEG');
      expect(editor.blocks()).toEqual(['hello']);
    });

    it('does not insert into another item when the item changes during the upload', async () => {
      const pending = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(pending);
      const { f, editor } = mountWithImages('one');
      const done = editor.uploadImages([png('a.png'), png('b.png')]);
      await waitForUploadCalls(1);
      f.componentRef.setInput('itemNumber', 4);
      f.componentRef.setInput('value', 'other');
      f.detectChanges();
      pending.next(attachment(1, 'a.png'));
      pending.complete();
      await done;
      expect(editor.blocks()).toEqual(['other']);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(1);
      expect(editor.imageBusy()).toBe(false);
    });

    it('leaves a pasted image to the browser when images are not enabled', () => {
      const { f } = mount('hello');
      const ev = paste(areas(f)[0]!, clipboard({ files: [png('image.png')] }));
      expect(ev.defaultPrevented).toBe(false);
      expect(apiStub.uploadAttachment).not.toHaveBeenCalled();
    });

    it('pastes text as usual when the clipboard has text, HTML and an image', () => {
      const { area } = mountWithImages('hello');
      const ev = paste(area, clipboard({ text: 'A1', html: true, files: [png('image.png')] }));
      expect(ev.defaultPrevented).toBe(false);
      expect(apiStub.uploadAttachment).not.toHaveBeenCalled();
    });

    it('turns the selection into a link when an https URL is pasted over it', async () => {
      const { f, host, editor } = mount('see docs here');
      const area = areas(f)[0]!;
      area.focus();
      area.setSelectionRange(4, 8);
      const ev = paste(area, clipboard({ text: ' https://example.com/a\n' }));
      expect(ev.defaultPrevented).toBe(true);
      expect(editor.blocks()).toEqual(['see [docs](https://example.com/a) here']);
      expect(host.texts.at(-1)).toBe('see [docs](https://example.com/a) here');
      f.detectChanges();
      await new Promise((r) => setTimeout(r, 0));
      expect(areas(f)[0]!.selectionStart).toBe('see [docs](https://example.com/a)'.length);
    });

    it('pastes a URL as usual without a selection, and plain text over a selection', () => {
      const { f, host } = mount('see docs');
      const area = areas(f)[0]!;
      area.focus();
      area.setSelectionRange(3, 3);
      expect(paste(area, clipboard({ text: 'https://example.com' })).defaultPrevented).toBe(false);
      area.setSelectionRange(4, 8);
      expect(paste(area, clipboard({ text: 'plain' })).defaultPrevented).toBe(false);
      expect(host.texts).toEqual([]);
    });

    it('refuses a pasted link that would exceed the description limit', () => {
      const body = 'a' + 'x'.repeat(DESCRIPTION_MAX_LEN - 1);
      const { f, host, editor } = mount(body);
      const area = areas(f)[0]!;
      area.focus();
      area.setSelectionRange(0, 1);
      const ev = paste(area, clipboard({ text: 'https://example.com' }));
      expect(ev.defaultPrevented).toBe(true);
      expect(editor.lengthError()).not.toBe('');
      expect(editor.blocks()).toEqual([body]);
      expect(host.texts).toEqual([]);
    });

    it('locks the blocks while images upload, so the insert position cannot move', async () => {
      const pending = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(pending);
      const { f, editor, area } = mountWithImages('ab');
      area.focus();
      area.setSelectionRange(2, 2);
      paste(area, clipboard({ files: [png('a.png')] }));
      await waitForUploadCalls(1);
      f.detectChanges();
      expect(area.readOnly).toBe(true);
      const enter = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true });
      area.dispatchEvent(enter);
      expect(enter.defaultPrevented).toBe(true);
      area.setSelectionRange(0, 1);
      const link = paste(area, clipboard({ text: 'https://example.com' }));
      expect(link.defaultPrevented).toBe(false);
      editor.openInsertMenu(0);
      editor.requestLink();
      expect(editor.insertMenuIndex()).toBeNull();
      expect(editor.blocks()).toEqual(['ab']);
      pending.next(attachment(1, 'a.png'));
      pending.complete();
      await settleUploads(editor);
      f.detectChanges();
      expect(editor.blocks()).toEqual(['ab![a.png](/api/items/by-number/3/attachments/1/content)']);
      expect(area.readOnly).toBe(false);
    });

    it('says so when more images arrive during an upload', async () => {
      const pending = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(pending);
      const { editor, area } = mountWithImages('ab');
      const done = editor.uploadImages([png('a.png')]);
      await waitForUploadCalls(1);
      const ev = paste(area, clipboard({ files: [png('b.png')] }));
      expect(ev.defaultPrevented).toBe(true);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(1);
      expect(editor.imageError()).toContain('添付の処理中');
      pending.next(attachment(1, 'a.png'));
      pending.complete();
      await done;
      expect(editor.imageError()).toBe('');
    });

    it('stops quietly when the editor is destroyed during an upload', async () => {
      const pending = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(pending);
      const { f, editor } = mountWithImages('ab');
      const done = editor.uploadImages([png('a.png'), png('b.png')]);
      await waitForUploadCalls(1);
      f.destroy();
      expect(() => {
        pending.next(attachment(1, 'a.png'));
        pending.complete();
      }).not.toThrow();
      await done;
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(1);
      expect(editor.blocks()).toEqual(['ab']);
    });

    it('does not insert when the project changes during an upload', async () => {
      const pending = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(pending);
      const { f, editor } = mountWithImages('ab');
      f.componentRef.setInput('projectId', 1);
      f.detectChanges();
      const done = editor.uploadImages([png('a.png')]);
      await waitForUploadCalls(1);
      f.componentRef.setInput('projectId', 2);
      f.detectChanges();
      pending.next(attachment(1, 'a.png'));
      await done;
      expect(editor.blocks()).toEqual(['ab']);
      expect(editor.imageBusy()).toBe(false);
    });

    it('does not show a failure on another item when the upload fails after a switch', async () => {
      const pending = new Subject<ReturnType<typeof attachment>>();
      apiStub.uploadAttachment.mockReturnValueOnce(pending);
      const { f, editor } = mountWithImages('one');
      const done = editor.uploadImages([png('a.png')]);
      await waitForUploadCalls(1);
      f.componentRef.setInput('itemNumber', 4);
      f.componentRef.setInput('value', 'other');
      f.detectChanges();
      pending.error({ error: { message: '添付はアイテムあたり20枚までです。' } });
      await done;
      expect(editor.imageError()).toBe('');
      expect(editor.imageBusy()).toBe(false);
    });

    it('stops at the description limit and keeps what fit', async () => {
      apiStub.uploadAttachment
        .mockReturnValueOnce(of(attachment(1, 'a.png')))
        .mockReturnValueOnce(of(attachment(2, 'b.png')));
      const first = '![a.png](/api/items/by-number/3/attachments/1/content)';
      const { editor } = mountWithImages('x'.repeat(DESCRIPTION_MAX_LEN - first.length));
      await editor.uploadImages([png('a.png'), png('b.png'), png('c.png')]);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(2);
      expect(editor.blocks()[0]).toContain('/attachments/1/content');
      expect(editor.blocks()[0]).not.toContain('/attachments/2/content');
      expect(editor.imageError()).not.toBe('');
      expect(editor.imageBusy()).toBe(false);
    });

    it('shows the reason from the server when an upload is refused', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(
        throwError(() => ({ error: { message: '添付はアイテムあたり20枚までです。' } })),
      );
      const { editor } = mountWithImages('');
      await editor.uploadImages([png('a.png')]);
      expect(editor.imageError()).toBe('添付はアイテムあたり20枚までです。');
    });

    it('leaves a URL paste to the browser while composing', () => {
      const { f, host } = mount('see docs');
      const area = areas(f)[0]!;
      area.focus();
      area.dispatchEvent(new Event('compositionstart', { bubbles: true }));
      area.setSelectionRange(4, 8);
      const ev = paste(area, clipboard({ text: 'https://example.com' }));
      expect(ev.defaultPrevented).toBe(false);
      expect(host.texts).toEqual([]);
    });

    it('does nothing on paste while disabled', () => {
      const f = TestBed.createComponent(DescriptionBlocksEditor);
      f.componentRef.setInput('value', 'hello');
      f.componentRef.setInput('itemNumber', 3);
      f.componentRef.setInput('attachmentField', 'description');
      f.componentRef.setInput('disabled', true);
      f.detectChanges();
      const ev = new Event('paste', { cancelable: true }) as ClipboardEvent;
      Object.defineProperty(ev, 'clipboardData', { value: clipboard({ files: [png('a.png')] }) });
      f.componentInstance.onPaste(0, ev);
      expect(ev.defaultPrevented).toBe(false);
      expect(apiStub.uploadAttachment).not.toHaveBeenCalled();
    });

    it('uploads every dropped image', async () => {
      apiStub.uploadAttachment
        .mockReturnValueOnce(of(attachment(1, 'a.png')))
        .mockReturnValueOnce(of(attachment(2, 'b.png')));
      const { editor } = mountWithImages('');
      const ev = new Event('drop', { cancelable: true }) as DragEvent;
      Object.defineProperty(ev, 'dataTransfer', {
        value: clipboard({ files: [png('a.png'), png('b.png')] }),
      });
      editor.onDrop(ev);
      await settleUploads(editor);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(2);
      expect(editor.blocks()[0]).toContain('/attachments/1/content');
      expect(editor.blocks()[0]).toContain('/attachments/2/content');
    });

    it('uploads a pasted video (over 5 MiB) and inserts the video markup', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(
        of(attachment(9, 'clip.mp4', 'video/mp4')),
      );
      const { editor, area } = mountWithImages('hello');
      const video = new File([new Uint8Array(20 * 1024 * 1024)], 'clip.mp4', { type: 'video/mp4' });
      const ev = paste(area, clipboard({ files: [video] }));
      expect(ev.defaultPrevented).toBe(true);
      await settleUploads(editor);
      expect(apiStub.uploadAttachment).toHaveBeenCalledTimes(1);
      expect(editor.blocks()[0]).toContain(
        '![clip.mp4](/api/items/by-number/3/attachments/9/content "video")',
      );
    });

    it('uploads a dropped empty-type .mov with a MIME filled from its extension', async () => {
      apiStub.uploadAttachment.mockReturnValueOnce(
        of(attachment(5, 'clip.mov', 'video/quicktime')),
      );
      const { editor } = mountWithImages('');
      const ev = new Event('drop', { cancelable: true }) as DragEvent;
      Object.defineProperty(ev, 'dataTransfer', {
        value: clipboard({ files: [png('clip.mov', '')] }),
      });
      editor.onDrop(ev);
      await settleUploads(editor);
      const sent = (apiStub.uploadAttachment.mock.calls[0] as unknown as [number, File])[1];
      expect(sent.type).toBe('video/quicktime');
      expect(editor.blocks()[0]).toBe(
        '![clip.mov](/api/items/by-number/3/attachments/5/content "video")',
      );
    });

    it('rejects a video over 25 MiB without uploading', async () => {
      const { editor } = mountWithImages('hello');
      const big = new File([new Uint8Array(25 * 1024 * 1024 + 1)], 'big.mp4', { type: 'video/mp4' });
      await editor.uploadImages([big]);
      expect(apiStub.uploadAttachment).not.toHaveBeenCalled();
      expect(editor.imageError()).toContain('動画は25MiB以下');
    });

    it('shows the rich preview for a body that is only a video, and offers video in accept', () => {
      const { f, editor } = mountWithImages(
        '![clip.mp4](/api/items/by-number/3/attachments/9/content "video")',
      );
      expect(editor.hasRichContent()).toBe(true);
      expect(f.nativeElement.querySelector('.blocks-preview video')).not.toBeNull();
      expect(editor.imageAccept).toContain('video/mp4');
      expect(editor.imageAccept).toContain('video/webm');
      expect(editor.imageAccept).toContain('video/quicktime');
    });

    it('lists an unreferenced chat video in the attachment list as a video element', () => {
      const { f } = mountWithImages('本文');
      apiStub.listAttachments.mockReturnValueOnce(
        of([
          {
            id: 21, itemId: 1, originalName: 'chat.mp4', contentType: 'video/mp4',
            field: 'description', byteSize: 10, createdAt: '',
          },
        ]),
      );
      f.componentRef.setInput('projectId', 7);
      f.detectChanges();
      const video = f.nativeElement.querySelector('.attachment-list video') as HTMLVideoElement;
      expect(video).not.toBeNull();
      expect(video.controls).toBe(true);
      expect(video.getAttribute('aria-label')).toBe('chat.mp4');
      expect(video.getAttribute('src')).toBe(
        '/api/items/by-number/3/attachments/21/content?projectId=7',
      );
      f.componentRef.setInput(
        'value',
        '![chat.mp4](/api/items/by-number/3/attachments/21/content "video")',
      );
      f.detectChanges();
      expect(f.nativeElement.querySelector('.attachment-list video')).toBeNull();
    });
  });
});
