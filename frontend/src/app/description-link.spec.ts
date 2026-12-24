import {
  buildAttachmentMarkup,
  buildAttachmentMarkupForKind,
  buildFileAttachmentMarkup,
  formatDescriptionLink,
  imageMarkupTitleKind,
  insertDescriptionLink,
  isBookmarkLink,
  normalizeDescriptionLinkLabel,
  normalizeDescriptionLinkUrl,
  normalizeImageDisplaySize,
  parseDescriptionLinks,
  setAttachmentImageDisplaySize,
} from './description-link';

describe('isBookmarkLink', () => {
  it('requires label === url and a valid https url', () => {
    const url = 'https://example.com/a';
    expect(isBookmarkLink(url, url)).toBe(true);
    expect(isBookmarkLink('Docs', url)).toBe(false);
    expect(isBookmarkLink('http://example.com', 'http://example.com')).toBe(false);
  });
});

describe('normalizeDescriptionLinkUrl', () => {
  it('accepts https and returns the trimmed same string', () => {
    expect(normalizeDescriptionLinkUrl('  https://Example.COM/path  ')).toBe(
      'https://Example.COM/path',
    );
  });

  it.each([
    ['http://example.com'],
    ['javascript:alert(1)'],
    ['data:text/html,hi'],
    ['/relative'],
    [''],
    ['https://' + 'a'.repeat(2041)],
    ['https://example.com/\npath'],
    ['https://example.com/\tpath'],
    ['https://example.com/\u0001x'],
    ['https://example.com/\u2028x'],
    ['https://example.com/\u2029x'],
    ['https://en.wikipedia.org/wiki/Foo_(bar)'],
  ])('rejects %j', (value) => {
    expect(normalizeDescriptionLinkUrl(value)).toBeNull();
  });
});

describe('normalizeDescriptionLinkLabel', () => {
  it('trims a valid label', () => {
    expect(normalizeDescriptionLinkLabel('  Docs  ')).toBe('Docs');
  });

  it('rejects empty or bracket-containing labels', () => {
    expect(normalizeDescriptionLinkLabel('   ')).toBeNull();
    expect(normalizeDescriptionLinkLabel('a]b')).toBeNull();
  });

  it('rejects labels that contain newlines', () => {
    expect(normalizeDescriptionLinkLabel('a\nb')).toBeNull();
  });
});

describe('formatDescriptionLink / insertDescriptionLink', () => {
  it('formats a markdown link', () => {
    expect(formatDescriptionLink('Docs', 'https://example.com')).toBe(
      '[Docs](https://example.com)',
    );
  });

  it('inserts at caret and replaces a selection', () => {
    const atCaret = insertDescriptionLink('hello', 5, 5, 'x', 'https://a.com');
    expect(atCaret).toEqual({ text: 'hello[x](https://a.com)', caret: 23 });

    const replaced = insertDescriptionLink('say hi there', 4, 6, 'hi', 'https://a.com');
    expect(replaced).toEqual({ text: 'say [hi](https://a.com) there', caret: 23 });
  });

  it('returns null when validation fails and leaves caller text unused', () => {
    expect(insertDescriptionLink('body', 0, 0, '', 'https://a.com')).toBeNull();
    expect(insertDescriptionLink('body', 0, 0, 'x', 'http://a.com')).toBeNull();
  });

  it('rejects inserts that would exceed 10000 characters', () => {
    const prefix = 'a'.repeat(9990);
    expect(insertDescriptionLink(prefix, 9990, 9990, 'lab', 'https://a.com')).toBeNull();
  });

  it('keeps the normalized url identical through insert and parse (L-018)', () => {
    const url = normalizeDescriptionLinkUrl('https://Example.COM/x')!;
    const inserted = insertDescriptionLink('', 0, 0, 'L', url)!;
    const segments = parseDescriptionLinks(inserted.text);
    expect(segments).toEqual([{ kind: 'link', label: 'L', url }]);
    expect(segments[0].kind === 'link' && segments[0].url).toBe(url);
  });
});

describe('parseDescriptionLinks', () => {
  it('returns plain text as a single text segment', () => {
    expect(parseDescriptionLinks('plain')).toEqual([{ kind: 'text', text: 'plain' }]);
  });

  it('parses a link with surrounding text', () => {
    expect(parseDescriptionLinks('see [Docs](https://example.com) now')).toEqual([
      { kind: 'text', text: 'see ' },
      { kind: 'link', label: 'Docs', url: 'https://example.com' },
      { kind: 'text', text: ' now' },
    ]);
  });

  it('keeps non-https markdown as text', () => {
    expect(parseDescriptionLinks('[x](javascript:alert(1))')).toEqual([
      { kind: 'text', text: '[x](javascript:alert(1))' },
    ]);
  });

  it('does not truncate parenthesized URLs into a shorter href', () => {
    const raw = '[W](https://en.wikipedia.org/wiki/Foo_(bar))';
    expect(parseDescriptionLinks(raw)).toEqual([{ kind: 'text', text: raw }]);
  });

  it('does not interpret HTML as markup', () => {
    expect(parseDescriptionLinks('<script>alert(1)</script>')).toEqual([
      { kind: 'text', text: '<script>alert(1)</script>' },
    ]);
  });

  it('parses same-item attachment images before links', () => {
    const src = '/api/items/by-number/7/attachments/3/content';
    expect(parseDescriptionLinks(`see ![pic](${src}) now`, 7)).toEqual([
      { kind: 'text', text: 'see ' },
      { kind: 'image', alt: 'pic', src, attachmentId: 3, displaySize: 'md' },
      { kind: 'text', text: ' now' },
    ]);
  });

  it('parses image display size from markdown title and defaults unknown to md', () => {
    const src = '/api/items/by-number/7/attachments/3/content';
    expect(parseDescriptionLinks(`![pic](${src} "lg")`, 7)).toEqual([
      { kind: 'image', alt: 'pic', src, attachmentId: 3, displaySize: 'lg' },
    ]);
    expect(parseDescriptionLinks(`![pic](${src} "nope")`, 7)[0]).toMatchObject({
      displaySize: 'md',
    });
    // No space before quotes → not a title; path fails attachment match → plain text.
    expect(parseDescriptionLinks(`![pic](${src}"lg")`, 7)).toEqual([
      { kind: 'text', text: `![pic](${src}"lg")` },
    ]);
    expect(normalizeImageDisplaySize('sm')).toBe('sm');
    expect(normalizeImageDisplaySize('x')).toBe('md');
  });

  it('builds markup with size title only for sm/lg and rewrites all occurrences', () => {
    expect(buildAttachmentMarkup(2, 9, 'a]b', 'md')).toBe(
      '![ab](/api/items/by-number/2/attachments/9/content)',
    );
    expect(buildAttachmentMarkup(2, 9, 'pic', 'lg')).toBe(
      '![pic](/api/items/by-number/2/attachments/9/content "lg")',
    );
    const src = '/api/items/by-number/7/attachments/3/content';
    const text = `![a](${src}) and ![b](${src} "sm")`;
    expect(setAttachmentImageDisplaySize(text, 7, 3, 'lg')).toBe(
      `![a](${src} "lg") and ![b](${src} "lg")`,
    );
    expect(setAttachmentImageDisplaySize(`![a](${src} "lg")`, 7, 3, 'md')).toBe(`![a](${src})`);
  });

  it('leaves external image markdown and other-item paths as text', () => {
    const external = '![x](https://evil.example/a.png)';
    expect(parseDescriptionLinks(external, 7)).toEqual([{ kind: 'text', text: external }]);
    const other = '![x](/api/items/by-number/8/attachments/3/content)';
    expect(parseDescriptionLinks(other, 7)).toEqual([{ kind: 'text', text: other }]);
  });

  it('sanitizes alt and builds markup', () => {
    expect(buildAttachmentMarkup(2, 9, 'a]b\nc')).toBe(
      '![abc](/api/items/by-number/2/attachments/9/content)',
    );
    expect(buildAttachmentMarkup(2, 9, '  ')).toBe(
      '![image](/api/items/by-number/2/attachments/9/content)',
    );
  });

  it('builds and parses same-item file attachment links', () => {
    expect(buildFileAttachmentMarkup(2, 9, 'a]b\nc')).toBe(
      '[abc](/api/items/by-number/2/attachments/9/content)',
    );
    expect(buildFileAttachmentMarkup(2, 9, '  ')).toBe(
      '[file](/api/items/by-number/2/attachments/9/content)',
    );
    const src = '/api/items/by-number/7/attachments/3/content';
    expect(parseDescriptionLinks(`see [doc.pdf](${src}) now`, 7)).toEqual([
      { kind: 'text', text: 'see ' },
      { kind: 'file', label: 'doc.pdf', src, attachmentId: 3 },
      { kind: 'text', text: ' now' },
    ]);
  });
});

describe('video attachment markup', () => {
  const src = '/api/items/by-number/7/attachments/3/content';

  it('builds video markup with the "video" title', () => {
    expect(buildAttachmentMarkupForKind('video', 7, 3, 'clip.mp4')).toBe(
      `![clip.mp4](${src} "video")`,
    );
    expect(buildAttachmentMarkupForKind('video', 7, 3, ' ')).toBe(`![video](${src} "video")`);
    expect(buildAttachmentMarkupForKind('image', 7, 3, 'a.png')).toBe(`![a.png](${src})`);
    expect(buildAttachmentMarkupForKind('file', 7, 3, 'a.pdf')).toBe(`[a.pdf](${src})`);
  });

  it('round-trips through the parser as kind video', () => {
    const markup = buildAttachmentMarkupForKind('video', 7, 3, 'clip.mp4');
    expect(parseDescriptionLinks(`before ${markup} after`, 7)).toEqual([
      { kind: 'text', text: 'before ' },
      { kind: 'video', label: 'clip.mp4', src, attachmentId: 3 },
      { kind: 'text', text: ' after' },
    ]);
  });

  it('keeps image titles as images and leaves other-item video paths as text', () => {
    expect(parseDescriptionLinks(`![a](${src} "sm")`, 7)).toEqual([
      { kind: 'image', alt: 'a', src, attachmentId: 3, displaySize: 'sm' },
    ]);
    const other = '![x](/api/items/by-number/8/attachments/3/content "video")';
    expect(parseDescriptionLinks(other, 7)).toEqual([{ kind: 'text', text: other }]);
  });

  it('does not rewrite video markup when setting an image display size', () => {
    const text = `![v](${src} "video") and ![i](${src} "sm")`;
    expect(setAttachmentImageDisplaySize(`![v](${src} "video")`, 7, 3, 'lg')).toBe(
      `![v](${src} "video")`,
    );
    expect(setAttachmentImageDisplaySize(text, 7, 3, 'lg')).toBe(
      `![v](${src} "video") and ![i](${src} "lg")`,
    );
  });
});

describe('imageMarkupTitleKind', () => {
  it('separates video from sizes', () => {
    expect(imageMarkupTitleKind('video')).toBe('video');
    expect(imageMarkupTitleKind('sm')).toBe('size');
    expect(imageMarkupTitleKind(null)).toBe('size');
  });

  it('size change rewrites "sm" but leaves "video" alone', () => {
    const src = '/api/items/by-number/7/attachments/3/content';
    expect(setAttachmentImageDisplaySize(`![a](${src} "sm")`, 7, 3, 'lg')).toBe(`![a](${src} "lg")`);
    expect(setAttachmentImageDisplaySize(`![a](${src} "video")`, 7, 3, 'lg')).toBe(
      `![a](${src} "video")`,
    );
  });
});

describe('image markup title table (parse and size change; same inputs as the backend deletion)', () => {
  const src = '/api/items/by-number/7/attachments/3/content';
  type Parsed = { kind: 'video' } | { kind: 'image'; displaySize: string } | { kind: 'text' };
  const cases: { name: string; title: string; parsed: Parsed; toLg: string }[] = [
    { name: 'video', title: ' "video"', parsed: { kind: 'video' }, toLg: ' "video"' },
    { name: 'sm', title: ' "sm"', parsed: { kind: 'image', displaySize: 'sm' }, toLg: ' "lg"' },
    { name: 'md', title: ' "md"', parsed: { kind: 'image', displaySize: 'md' }, toLg: ' "lg"' },
    { name: 'lg', title: ' "lg"', parsed: { kind: 'image', displaySize: 'lg' }, toLg: ' "lg"' },
    { name: 'no title', title: '', parsed: { kind: 'image', displaySize: 'md' }, toLg: ' "lg"' },
    { name: 'unknown title', title: ' "xl"', parsed: { kind: 'image', displaySize: 'md' }, toLg: ' "lg"' },
    { name: 'unclosed quote', title: ' "video', parsed: { kind: 'text' }, toLg: ' "video' },
    {
      name: 'newline in title',
      title: ' "vi\ndeo"',
      parsed: { kind: 'image', displaySize: 'md' },
      toLg: ' "lg"',
    },
  ];

  for (const c of cases) {
    it(c.name, () => {
      const text = `![a](${src}${c.title})`;
      const segs = parseDescriptionLinks(text, 7);
      const first = segs[0];
      if (c.parsed.kind === 'text') {
        expect(segs.every((s) => s.kind === 'text')).toBe(true);
      } else if (c.parsed.kind === 'video') {
        expect(first.kind).toBe('video');
      } else {
        expect(first.kind).toBe('image');
        expect(first.kind === 'image' && first.displaySize).toBe(c.parsed.displaySize);
      }
      expect(setAttachmentImageDisplaySize(text, 7, 3, 'lg')).toBe(`![a](${src}${c.toLg})`);
    });
  }
});
