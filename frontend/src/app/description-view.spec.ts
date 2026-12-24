import { describe, expect, it } from 'vitest';
import {
  buildAttachmentMarkup,
  buildAttachmentMarkupForKind,
  buildFileAttachmentMarkup,
  parseDescriptionLinks,
} from './description-link';
import {
  buildDescriptionView,
  collectBookmarkUrls,
  descriptionEditorPreview,
  itemReferenceNumbers,
} from './description-view';

describe('buildDescriptionView', () => {
  it('keeps the whole text as one paragraph when block syntax is off', () => {
    const text = '# a\n\n[l](https://e.com)\n';
    expect(buildDescriptionView(text, 7, false)).toEqual([
      { kind: 'paragraph', segments: parseDescriptionLinks(text, 7) },
    ]);
    expect(buildDescriptionView('', 7, false)).toEqual([
      { kind: 'paragraph', segments: [{ kind: 'text', text: '' }] },
    ]);
  });

  it('promotes a sole [url](url) paragraph to bookmark when enabled', () => {
    const url = 'https://example.com/x';
    const text = `[${url}](${url})`;
    expect(buildDescriptionView(text, 7, true, { promoteBookmarks: true })).toEqual([
      {
        kind: 'paragraph',
        segments: [{ kind: 'bookmark', label: url, url }],
      },
    ]);
    expect(buildDescriptionView(text, 7, true)).toEqual([
      {
        kind: 'paragraph',
        segments: [{ kind: 'link', label: url, url }],
      },
    ]);
  });

  it('collects bookmark urls from paragraph blocks only', () => {
    const url = 'https://a.example/';
    expect(
      collectBookmarkUrls([
        { kind: 'paragraph', segments: [{ kind: 'bookmark', label: url, url }] },
        {
          kind: 'heading',
          level: 1,
          segments: [{ kind: 'bookmark', label: 'https://b.example/', url: 'https://b.example/' }],
        },
      ]),
    ).toEqual([url]);
  });

  it('does not promote named links or list items', () => {
    const url = 'https://example.com/x';
    expect(
      buildDescriptionView(`[GitHub](${url})`, 7, true, { promoteBookmarks: true }),
    ).toEqual([
      {
        kind: 'paragraph',
        segments: [{ kind: 'link', label: 'GitHub', url }],
      },
    ]);
    expect(
      buildDescriptionView(`- [${url}](${url})`, 7, true, { promoteBookmarks: true }),
    ).toEqual([
      {
        kind: 'bullet-list',
        items: [[{ kind: 'link', label: url, url }]],
      },
    ]);
  });

  it('parses links and images inside blocks', () => {
    const img = buildAttachmentMarkup(7, 3, 'pic');
    const view = buildDescriptionView(
      `# [h](https://e.com)\n- ${img}\n- [x] [t](https://e.com)\n> q\npara`,
      7,
      true,
    );
    expect(view).toEqual([
      { kind: 'heading', level: 1, segments: [{ kind: 'link', label: 'h', url: 'https://e.com' }] },
      { kind: 'bullet-list', items: [parseDescriptionLinks(img, 7)] },
      {
        kind: 'task-list',
        items: [
          {
            checked: true,
            label: 't',
            segments: [{ kind: 'link', label: 't', url: 'https://e.com' }],
          },
        ],
      },
      { kind: 'quote', segments: [{ kind: 'text', text: 'q' }] },
      { kind: 'paragraph', segments: [{ kind: 'text', text: 'para' }] },
    ]);
    expect((view[1] as { items: { kind: string }[][] }).items[0]![0]!.kind).toBe('image');
  });

  it('keeps image and link markup inside code as plain text', () => {
    const img = buildAttachmentMarkup(7, 3, 'pic');
    expect(buildDescriptionView(`\`\`\`\n${img}\n[l](https://e.com)\n\`\`\``, 7, true)).toEqual([
      { kind: 'code', text: `${img}\n[l](https://e.com)` },
    ]);
  });

  it('labels task checkboxes with the item text or a fallback', () => {
    expect(buildDescriptionView('- [x] 買う\n- [ ]', 7, true)).toEqual([
      {
        kind: 'task-list',
        items: [
          { checked: true, label: '買う', segments: [{ kind: 'text', text: '買う' }] },
          { checked: false, label: 'チェック項目', segments: [{ kind: 'text', text: '' }] },
        ],
      },
    ]);
  });

  it('names task checkboxes by image alt text instead of markup', () => {
    const view = buildDescriptionView('- [ ] ' + buildAttachmentMarkup(7, 3, 'pic'), 7, true);
    expect(view[0]).toMatchObject({ kind: 'task-list', items: [{ checked: false, label: 'pic' }] });
  });

  it('names task checkboxes by file attachment labels', () => {
    const view = buildDescriptionView(
      '- [ ] ' + buildFileAttachmentMarkup(7, 3, 'doc.pdf'),
      7,
      true,
    );
    expect(view[0]).toMatchObject({
      kind: 'task-list',
      items: [{ checked: false, label: 'doc.pdf' }],
    });
  });
});

describe('descriptionEditorPreview', () => {
  const image = buildAttachmentMarkup(7, 3, 'pic');

  it('keeps rich content in order without repeating ordinary paragraphs', () => {
    const file = buildFileAttachmentMarkup(7, 5, 'doc.pdf');
    const url = 'https://example.com/';
    const blocks = buildDescriptionView(
      [
        '本文',
        '# 見出し',
        `前${image}中[link](${url})${file}${image}後`,
        '- 箇条書き',
        `[${url}](${url})`,
      ].join('\n'),
      7,
      true,
      { promoteBookmarks: true },
    );
    const preview = descriptionEditorPreview(blocks);
    const kinds = preview.map((block) =>
      block.kind === 'paragraph' ? block.segments.map((seg) => seg.kind) : block.kind,
    );
    expect(kinds).toEqual(['heading', ['image'], ['link'], ['file'], ['image'], 'bullet-list', ['bookmark']]);
    expect(blocks[0]).toMatchObject({ segments: [{ text: '本文' }] });
  });

  it('keeps ordinary paragraphs when images occur only in lists or code', () => {
    const blocks = buildDescriptionView(['本文', '- ' + image, '```', image, '```'].join('\n'), 7, true);
    expect(descriptionEditorPreview(blocks)).toEqual(blocks);
  });
});

describe('video segments', () => {
  const video = buildAttachmentMarkupForKind('video', 7, 3, 'clip.mp4');

  it('uses the video label for a task checkbox name', () => {
    const [block] = buildDescriptionView(`- [ ] ${video}`, 7, true);
    expect(block).toMatchObject({ kind: 'task-list', items: [{ label: 'clip.mp4' }] });
  });

  it('keeps a video segment in the editor preview even though text is dropped', () => {
    const blocks = buildDescriptionView(`説明\n\n${video}`, 7, true);
    const preview = descriptionEditorPreview(blocks);
    expect(preview).toEqual([
      {
        kind: 'paragraph',
        segments: [{ kind: 'video', label: 'clip.mp4', src: expect.any(String), attachmentId: 3 }],
      },
    ]);
  });
});

describe('itemReferenceNumbers', () => {
  it('collects from every block but code, ascending and unique', () => {
    const text = '#5\n\n# #4\n\n- #3\n\n1. #2\n\n- [ ] #1\n\n> #5\n\n```\n#9\n```';
    expect(itemReferenceNumbers(buildDescriptionView(text, 1, true))).toEqual([1, 2, 3, 4, 5]);
  });

  it('keeps the references in the preview of a description with media', () => {
    const image = '![a](/api/items/by-number/1/attachments/2/content)';
    const preview = descriptionEditorPreview(buildDescriptionView(`本文 #7\n${image}`, 1, true));
    expect(itemReferenceNumbers(preview)).toEqual([7]);
  });
});
