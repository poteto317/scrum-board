import {
  type DescriptionSegment,
  isBookmarkLink,
  parseDescriptionLinks,
} from './description-link';
import { parseDescriptionMarkdown } from './description-markdown';

/** Display form: inline links/images already parsed; code stays raw text. */
export type DescriptionViewBlock =
  | { kind: 'paragraph'; segments: DescriptionSegment[] }
  | { kind: 'heading'; level: 1 | 2 | 3; segments: DescriptionSegment[] }
  | { kind: 'bullet-list'; items: DescriptionSegment[][] }
  | { kind: 'ordered-list'; start: number; items: DescriptionSegment[][] }
  | {
      kind: 'task-list';
      items: { checked: boolean; label: string; segments: DescriptionSegment[] }[];
    }
  | { kind: 'quote'; segments: DescriptionSegment[] }
  | { kind: 'code'; text: string }
  | { kind: 'rule' };

export type BuildDescriptionViewOptions = {
  /** When true, promote a sole bookmark-shaped link in a paragraph to `bookmark`. */
  promoteBookmarks?: boolean;
};

const TASK_LABEL_FALLBACK = 'チェック項目';

/** Readable name for a task checkbox: plain text, link/file labels, image alts. */
function taskLabel(segments: DescriptionSegment[]): string {
  const label = segments
    .map((seg) => {
      switch (seg.kind) {
        case 'text':
        case 'item-ref':
          return seg.text;
        case 'link':
        case 'bookmark':
        case 'file':
        case 'video':
          return seg.label;
        case 'image':
          return seg.alt;
      }
    })
    .join('')
    .trim();
  return label || TASK_LABEL_FALLBACK;
}

/** Bookmark URLs from paragraph blocks only (for link-preview batching). */
export function collectBookmarkUrls(blocks: DescriptionViewBlock[]): string[] {
  const urls: string[] = [];
  for (const block of blocks) {
    if (block.kind !== 'paragraph') continue;
    for (const seg of block.segments) {
      if (seg.kind === 'bookmark') urls.push(seg.url);
    }
  }
  return urls;
}

/** Item numbers written anywhere in the blocks, ascending and unique. */
export function itemReferenceNumbers(blocks: DescriptionViewBlock[]): number[] {
  const numbers = new Set<number>();
  const collect = (segments: DescriptionSegment[]) => {
    for (const seg of segments) if (seg.kind === 'item-ref') numbers.add(seg.number);
  };
  for (const block of blocks) {
    switch (block.kind) {
      case 'paragraph':
      case 'heading':
      case 'quote':
        collect(block.segments);
        break;
      case 'bullet-list':
      case 'ordered-list':
        block.items.forEach(collect);
        break;
      case 'task-list':
        block.items.forEach((item) => collect(item.segments));
        break;
    }
  }
  return [...numbers].sort((a, b) => a - b);
}

function promoteParagraphBookmarks(segments: DescriptionSegment[]): DescriptionSegment[] {
  const meaningful = segments.filter((seg) => !(seg.kind === 'text' && seg.text.trim() === ''));
  if (meaningful.length !== 1 || meaningful[0].kind !== 'link') return segments;
  const link = meaningful[0];
  if (!isBookmarkLink(link.label, link.url)) return segments;
  return segments.map((seg) =>
    seg === link ? { kind: 'bookmark' as const, label: link.label, url: link.url } : seg,
  );
}

/**
 * Display blocks for `DescriptionRichText`. With `blockSyntax` off the whole text is one
 * paragraph. Pass `promoteBookmarks` for description/solution bookmark cards; leave it off for comments.
 */
export function buildDescriptionView(
  text: string,
  itemNumber: number,
  blockSyntax: boolean,
  options?: BuildDescriptionViewOptions,
): DescriptionViewBlock[] {
  const promote = options?.promoteBookmarks === true;
  const inline = (s: string) => parseDescriptionLinks(s, itemNumber);
  const paragraphSegments = (s: string) => {
    const segs = inline(s);
    return promote ? promoteParagraphBookmarks(segs) : segs;
  };
  if (!blockSyntax) return [{ kind: 'paragraph', segments: paragraphSegments(text) }];
  return parseDescriptionMarkdown(text).map((block): DescriptionViewBlock => {
    switch (block.kind) {
      case 'paragraph':
        return { kind: 'paragraph', segments: paragraphSegments(block.text) };
      case 'quote':
        return { kind: 'quote', segments: inline(block.text) };
      case 'heading':
        return { kind: 'heading', level: block.level, segments: inline(block.text) };
      case 'bullet-list':
        return { kind: 'bullet-list', items: block.items.map(inline) };
      case 'ordered-list':
        return { kind: 'ordered-list', start: block.start, items: block.items.map(inline) };
      case 'task-list':
        return {
          kind: 'task-list',
          items: block.items.map((item) => {
            const segments = inline(item.text);
            return { checked: item.checked, label: taskLabel(segments), segments };
          }),
        };
      case 'code':
      case 'rule':
        return block;
    }
  });
}

/** 画像・動画付きの説明を編集中は、入力欄と重複する通常段落の本文だけを省く。 */
export function descriptionEditorPreview(blocks: DescriptionViewBlock[]): DescriptionViewBlock[] {
  const hasMedia = blocks.some(
    (block) =>
      block.kind === 'paragraph' &&
      block.segments.some((seg) => seg.kind === 'image' || seg.kind === 'video'),
  );
  if (!hasMedia) return blocks;

  const preview: DescriptionViewBlock[] = [];
  for (const block of blocks) {
    if (block.kind !== 'paragraph') {
      preview.push(block);
      continue;
    }
    for (const seg of block.segments) {
      if (seg.kind !== 'text') preview.push({ kind: 'paragraph', segments: [seg] });
    }
  }
  return preview;
}
