import { TestBed } from '@angular/core/testing';
import { Subject, of } from 'rxjs';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import {
  SCRUM_ATTACHMENT_MIME,
  encodeAttachmentDragPayload,
} from './attachment-dnd';
import {
  buildAttachmentMarkup,
  buildAttachmentMarkupForKind,
  buildFileAttachmentMarkup,
} from './description-link';
import { DescriptionRichText } from './description-rich-text';

describe('DescriptionRichText', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.restoreAllMocks();
  });

  function mount(opts: {
    text: string;
    itemNumber: number;
    draggableImages?: boolean;
    canDelete?: boolean;
    canChangeImageSize?: boolean;
    blockSyntax?: boolean;
    headingStart?: 2 | 3;
    promoteBookmarks?: boolean;
    linkTitles?: Record<string, string>;
  }) {
    TestBed.configureTestingModule({ imports: [DescriptionRichText] });
    const f = TestBed.createComponent(DescriptionRichText);
    f.componentRef.setInput('text', opts.text);
    f.componentRef.setInput('itemNumber', opts.itemNumber);
    if (opts.headingStart) f.componentRef.setInput('headingStart', opts.headingStart);
    f.componentRef.setInput('draggableImages', opts.draggableImages ?? false);
    f.componentRef.setInput('canDelete', opts.canDelete ?? false);
    f.componentRef.setInput('canChangeImageSize', opts.canChangeImageSize ?? false);
    f.componentRef.setInput('blockSyntax', opts.blockSyntax ?? false);
    f.componentRef.setInput('promoteBookmarks', opts.promoteBookmarks ?? false);
    f.componentRef.setInput('linkTitles', opts.linkTitles ?? {});
    f.detectChanges();
    return f;
  }

  it('keeps the body alongside images in the default reader', () => {
    const text = '説明文\n\n' + buildAttachmentMarkup(7, 3, 'pic');
    const f = mount({ text, itemNumber: 7, blockSyntax: true });
    expect(f.nativeElement.textContent).toContain('説明文');
    expect(f.nativeElement.querySelector('img')).not.toBeNull();
  });

  it('renders bookmark cards when promoteBookmarks is on', () => {
    const url = 'https://example.com/doc';
    const f = mount({
      text: `[${url}](${url})`,
      itemNumber: 7,
      promoteBookmarks: true,
      linkTitles: { [url]: 'Example Doc' },
    });
    const card = f.nativeElement.querySelector('a.rich-bookmark') as HTMLAnchorElement;
    expect(card).toBeTruthy();
    expect(card.href).toBe('https://example.com/doc');
    expect(card.querySelector('.rich-bookmark-title')?.textContent).toBe('Example Doc');
    expect(card.getAttribute('target')).toBe('_blank');
    expect(card.getAttribute('rel')).toContain('noopener');
  });

  it('reuses parsed segments across change detection and unrelated input changes', () => {
    const f = mount({ text: '[see](https://example.com)', itemNumber: 7 });
    const blocks = f.componentInstance.blocks();
    f.detectChanges();
    f.componentRef.setInput('canDelete', true);
    f.componentRef.setInput('draggableImages', true);
    f.detectChanges();
    expect(f.componentInstance.blocks()).toBe(blocks);
    expect(f.nativeElement.querySelector('a').href).toBe('https://example.com/');
  });

  it('reparses and updates the display when text or item number changes', () => {
    const f = mount({ text: 'before', itemNumber: 7 });
    const before = f.componentInstance.blocks();
    f.componentRef.setInput('text', buildAttachmentMarkup(7, 3, 'pic'));
    f.detectChanges();
    const image = f.componentInstance.blocks();
    expect(image).not.toBe(before);
    expect(f.nativeElement.querySelector('img')).toBeTruthy();
    f.componentRef.setInput('itemNumber', 8);
    f.detectChanges();
    expect(f.componentInstance.blocks()).not.toBe(image);
    expect(f.nativeElement.querySelector('img')).toBeNull();
  });

  it('loads attachment images lazily and decodes them asynchronously', () => {
    const f = mount({ text: buildAttachmentMarkup(7, 3, 'pic'), itemNumber: 7 });
    const img = f.nativeElement.querySelector('img') as HTMLImageElement;
    expect(img.getAttribute('loading')).toBe('lazy');
    expect(img.getAttribute('decoding')).toBe('async');
  });

  it('renders same-item file attachments as download links', () => {
    const markup = buildFileAttachmentMarkup(7, 3, 'doc.pdf');
    const f = mount({ text: markup, itemNumber: 7, canDelete: true });
    const link = f.nativeElement.querySelector('a[href*="/attachments/3/content"]') as HTMLAnchorElement;
    expect(link.textContent).toBe('doc.pdf');
    expect(link.getAttribute('href')).toContain('/attachments/3/content');
    expect(f.nativeElement.querySelector('button[aria-label="ファイルを削除: doc.pdf"]')).toBeTruthy();
  });

  it('sets custom MIME on image dragstart when draggableImages', () => {
    const markup = buildAttachmentMarkup(7, 3, 'pic');
    const f = mount({ text: `before ${markup} after`, itemNumber: 7, draggableImages: true });
    const img = f.nativeElement.querySelector('img') as HTMLImageElement;
    expect(img.getAttribute('draggable')).toBe('true');
    const setData = vi.fn();
    const dt = { setData, effectAllowed: 'uninitialized' };
    const ev = new Event('dragstart', { bubbles: true }) as DragEvent;
    Object.defineProperty(ev, 'dataTransfer', { value: dt });
    img.dispatchEvent(ev);
    expect(setData).toHaveBeenCalledWith(
      SCRUM_ATTACHMENT_MIME,
      encodeAttachmentDragPayload({ itemNumber: 7, attachmentId: 3, alt: 'pic' }),
    );
    expect(dt.effectAllowed).toBe('copy');
  });

  it('does not set MIME when draggableImages is false', () => {
    const markup = buildAttachmentMarkup(7, 3, 'pic');
    const f = mount({ text: markup, itemNumber: 7, draggableImages: false });
    const img = f.nativeElement.querySelector('img') as HTMLImageElement;
    expect(img.getAttribute('draggable')).toBe('false');
    const setData = vi.fn();
    const ev = new Event('dragstart', { bubbles: true }) as DragEvent;
    Object.defineProperty(ev, 'dataTransfer', {
      value: { setData, effectAllowed: 'uninitialized' },
    });
    img.dispatchEvent(ev);
    expect(setData).not.toHaveBeenCalled();
  });

  it('delete button is not draggable', () => {
    const markup = buildAttachmentMarkup(7, 3, 'pic');
    const f = mount({
      text: markup,
      itemNumber: 7,
      draggableImages: true,
      canDelete: true,
    });
    const btn = f.nativeElement.querySelector('.rich-image-delete') as HTMLButtonElement;
    expect(btn).toBeTruthy();
    expect(btn.getAttribute('draggable')).toBeNull();
  });

  describe('block syntax', () => {
    const all = [
      '# A',
      '## B',
      '### C',
      '- x',
      '2. y',
      '- [x] done',
      '- [ ] todo',
      '> q',
      '---',
      '```',
      '<b>z</b>',
      '```',
    ].join('\n');

    it('starts the headings at the level asked for', () => {
      const f = mount({ text: all, itemNumber: 7, blockSyntax: true, headingStart: 3 });
      const headings = [...f.nativeElement.querySelectorAll('.rich-heading')] as HTMLElement[];
      expect(headings.map((h) => h.tagName + h.textContent)).toEqual(['H3A', 'H4B', 'H5C']);
    });

    it('renders headings, lists, tasks, quotes, rules and code as elements', () => {
      const f = mount({ text: all, itemNumber: 7, blockSyntax: true });
      const el = f.nativeElement as HTMLElement;
      expect(el.querySelector('h2')!.textContent).toBe('A');
      expect(el.querySelector('h3')!.textContent).toBe('B');
      expect(el.querySelector('h4')!.textContent).toBe('C');
      expect(el.querySelector('ul:not(.rich-task-list) li')!.textContent).toBe('x');
      const ol = el.querySelector('ol')!;
      expect(ol.getAttribute('start')).toBe('2');
      expect(ol.querySelector('li')!.textContent).toBe('y');
      const checks = el.querySelectorAll<HTMLInputElement>('input[type="checkbox"]');
      expect(checks.length).toBe(2);
      expect([...checks].map((c) => c.disabled)).toEqual([true, true]);
      expect([...checks].map((c) => c.checked)).toEqual([true, false]);
      expect([...checks].map((c) => c.getAttribute('aria-label'))).toEqual(['done', 'todo']);
      expect(el.querySelector('blockquote')!.textContent).toBe('q');
      expect([...el.querySelectorAll('.rich-task-text')].map((t) => t.textContent)).toEqual(['done', 'todo']);
      expect(el.querySelector('hr')).toBeTruthy();
      expect(el.querySelector('pre > code')!.textContent).toBe('<b>z</b>');
      expect(el.querySelector('b')).toBeNull();
    });

    it('does not interpret HTML in paragraphs', () => {
      const f = mount({ text: 'a <b>x</b> <img src=x>', itemNumber: 7, blockSyntax: true });
      const el = f.nativeElement as HTMLElement;
      expect(el.querySelector('b')).toBeNull();
      expect(el.querySelector('img')).toBeNull();
      expect(el.querySelector('.rich-paragraph')!.textContent).toBe('a <b>x</b> <img src=x>');
    });

    it('keeps markup as plain text when block syntax is off (comments, solutions)', () => {
      const f = mount({ text: '# A\n- x\n---', itemNumber: 7 });
      const el = f.nativeElement.querySelector('.rich-text') as HTMLElement;
      expect(el.querySelector('h2, ul, hr')).toBeNull();
      expect(el.querySelector('.rich-paragraph')!.textContent).toBe('# A\n- x\n---');
    });

    it('does not render images inside code but does inside list items', () => {
      const img = buildAttachmentMarkup(7, 3, 'pic');
      const code = mount({ text: '```\n' + img + '\n```', itemNumber: 7, blockSyntax: true });
      expect(code.nativeElement.querySelector('img')).toBeNull();
      expect(code.nativeElement.querySelector('pre code').textContent).toBe(img);
      TestBed.resetTestingModule();
      const list = mount({ text: '- ' + img, itemNumber: 7, blockSyntax: true, canDelete: true });
      expect(list.nativeElement.querySelector('li img')).toBeTruthy();
      expect(list.nativeElement.querySelector('li .rich-image-delete')).toBeTruthy();
    });
  });

  it('applies display-size classes and emits size changes', () => {
    const f = mount({
      text: buildAttachmentMarkup(7, 3, 'pic', 'lg'),
      itemNumber: 7,
      canChangeImageSize: true,
    });
    const wrap = f.nativeElement.querySelector('.rich-image') as HTMLElement;
    expect(wrap.classList.contains('rich-image--lg')).toBe(true);
    // jsdom 31+ resolves rem inside min() to px, as browsers do for computed values; older jsdom kept 48rem.
    expect(getComputedStyle(wrap.querySelector('img')!).maxWidth).toMatch(/^min\(100%, (48rem|768px)\)$/);
    const sizeSpy = vi.fn();
    f.componentInstance.imageDisplaySize.subscribe(sizeSpy);
    (f.nativeElement.querySelector('button[aria-label="小"]') as HTMLButtonElement).click();
    f.detectChanges();
    expect(sizeSpy).toHaveBeenCalledWith({ attachmentId: 3, size: 'sm' });
  });

  it('opens lightbox on image click and ignores backdrop click', () => {
    const proto = HTMLDialogElement.prototype as {
      showModal?: () => void;
      close?: () => void;
    };
    const origShow = proto.showModal;
    const origClose = proto.close;
    let open = false;
    proto.showModal = function (this: HTMLDialogElement) {
      open = true;
      this.setAttribute('open', '');
    };
    proto.close = function (this: HTMLDialogElement) {
      open = false;
      this.removeAttribute('open');
      this.dispatchEvent(new Event('close'));
    };
    try {
      const f = mount({
        text: buildAttachmentMarkup(7, 3, 'pic', 'lg'),
        itemNumber: 7,
        canChangeImageSize: true,
        canDelete: true,
      });
      const img = f.nativeElement.querySelector('.rich-image img') as HTMLImageElement;
      expect(img.getAttribute('tabindex')).toBe('-1');
      img.click();
      f.detectChanges();
      expect(open).toBe(true);
      expect(f.nativeElement.querySelector('dialog[open]')).toBeTruthy();
      (f.nativeElement.querySelector('dialog') as HTMLDialogElement).click();
      f.detectChanges();
      expect(open).toBe(true);
      (f.nativeElement.querySelector('button[aria-label="閉じる"]') as HTMLButtonElement).click();
      f.detectChanges();
      expect(open).toBe(false);
      const del = f.nativeElement.querySelector('.rich-image-delete') as HTMLButtonElement;
      del.click();
      f.detectChanges();
      expect(open).toBe(false);
      const dialog = f.nativeElement.querySelector('dialog') as HTMLDialogElement;
      open = true;
      dialog.setAttribute('open', '');
      dialog.dispatchEvent(new Event('cancel', { cancelable: true }));
      // Native Escape closes via dialog; simulate close path.
      proto.close!.call(dialog);
      f.detectChanges();
      expect(open).toBe(false);
    } finally {
      proto.showModal = origShow;
      proto.close = origClose;
    }
  });

  it('hides size controls when canChangeImageSize is false but still opens lightbox', () => {
    const proto = HTMLDialogElement.prototype as { showModal?: () => void };
    const origShow = proto.showModal;
    let opened = false;
    proto.showModal = function (this: HTMLDialogElement) {
      opened = true;
      this.setAttribute('open', '');
    };
    try {
      const f = mount({
        text: buildAttachmentMarkup(7, 3, 'pic'),
        itemNumber: 7,
        canChangeImageSize: false,
      });
      expect(f.nativeElement.querySelector('.rich-image-size')).toBeNull();
      (f.nativeElement.querySelector('img') as HTMLImageElement).click();
      f.detectChanges();
      expect(opened).toBe(true);
    } finally {
      proto.showModal = origShow;
    }
  });
});

describe('DescriptionRichText video', () => {
  afterEach(() => {
    TestBed.resetTestingModule();
  });

  function mountVideo(canDelete: boolean, canChangeImageSize: boolean) {
    TestBed.configureTestingModule({ imports: [DescriptionRichText] });
    const f = TestBed.createComponent(DescriptionRichText);
    f.componentRef.setInput('text', buildAttachmentMarkupForKind('video', 7, 3, 'clip.mp4'));
    f.componentRef.setInput('itemNumber', 7);
    f.componentRef.setInput('canDelete', canDelete);
    f.componentRef.setInput('canChangeImageSize', canChangeImageSize);
    f.detectChanges();
    return f;
  }

  it('renders a controls video with metadata preload and no size buttons', () => {
    const f = mountVideo(true, true);
    const el = f.nativeElement as HTMLElement;
    const video = el.querySelector('video') as HTMLVideoElement;
    expect(video).not.toBeNull();
    expect(video.controls).toBe(true);
    expect(video.getAttribute('preload')).toBe('metadata');
    expect(video.getAttribute('src')).toBe('/api/items/by-number/7/attachments/3/content');
    expect(el.querySelector('img')).toBeNull();
    expect(el.querySelectorAll('.rich-image-size-btn')).toHaveLength(0);
  });

  it('emits delete for the video', () => {
    const f = mountVideo(true, false);
    const spy = vi.fn();
    f.componentInstance.deleteImage.subscribe(spy);
    (f.nativeElement.querySelector('.rich-attachment-delete') as HTMLButtonElement).click();
    expect(spy).toHaveBeenCalledWith(3);
  });

  it('hides the delete button when not deletable', () => {
    const f = mountVideo(false, false);
    expect(f.nativeElement.querySelector('.rich-attachment-delete')).toBeNull();
  });

  describe('item references', () => {
    const itemTitles = vi.fn();

    function mountRefs(text: string, projectId?: number) {
      itemTitles.mockReset();
      itemTitles.mockReturnValue(of({ items: [{ number: 3, title: '題名' }] }));
      TestBed.configureTestingModule({
        imports: [DescriptionRichText],
        providers: [{ provide: Api, useValue: { itemTitles } }],
      });
      const f = TestBed.createComponent(DescriptionRichText);
      f.componentRef.setInput('text', text);
      f.componentRef.setInput('itemNumber', 1);
      f.componentRef.setInput('projectId', projectId);
      f.detectChanges();
      return f;
    }
    const settle = async (f: ReturnType<typeof mountRefs>) => {
      await vi.advanceTimersByTimeAsync(300);
      f.detectChanges();
    };

    beforeEach(() => vi.useFakeTimers());
    afterEach(() => vi.useRealTimers());

    it('links a resolved number in a new tab and leaves the others as typed', async () => {
      const f = mountRefs('#3 と #4', 2);
      await settle(f);
      const link = f.nativeElement.querySelector('a.rich-item-ref') as HTMLAnchorElement;
      expect(link.getAttribute('href')).toBe('/items/3?project=2');
      expect(link.target).toBe('_blank');
      expect(link.textContent?.trim()).toBe('ITEM-003 · 題名');
      expect(f.nativeElement.textContent).toContain('#4');
    });

    it('asks again only when the numbers or the project change', async () => {
      const f = mountRefs('#3', 2);
      await settle(f);
      f.componentRef.setInput('text', '#3 追記');
      await settle(f);
      expect(itemTitles).toHaveBeenCalledTimes(1);
      f.componentRef.setInput('projectId', 5);
      f.detectChanges();
      expect(f.nativeElement.querySelector('a.rich-item-ref')).toBeNull();
      await settle(f);
      expect(itemTitles).toHaveBeenLastCalledWith(5, [3]);
    });

    it('ignores a late answer for the previous project', async () => {
      const f = mountRefs('#3', 2);
      const late = new Subject<{ items: { number: number; title: string }[] }>();
      itemTitles.mockReturnValue(late);
      await settle(f);
      f.componentRef.setInput('projectId', 5);
      f.detectChanges();
      late.next({ items: [{ number: 3, title: '旧' }] });
      late.complete();
      f.detectChanges();
      expect(f.nativeElement.querySelector('a.rich-item-ref')).toBeNull();
    });

    it('does not call the API when destroyed before the wait ends', async () => {
      const f = mountRefs('#3', 2);
      f.destroy();
      await vi.advanceTimersByTimeAsync(300);
      expect(itemTitles).not.toHaveBeenCalled();
    });

    it('does not call the API without a project or without numbers', async () => {
      await settle(mountRefs('#3'));
      expect(itemTitles).not.toHaveBeenCalled();
      TestBed.resetTestingModule();
      await settle(mountRefs('本文', 2));
      expect(itemTitles).not.toHaveBeenCalled();
    });
  });
});
