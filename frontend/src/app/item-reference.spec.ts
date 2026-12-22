import { describe, expect, it } from 'vitest';
import { splitItemReferences } from './item-reference';

const numbers = (text: string) =>
  splitItemReferences(text).flatMap((part) => (part.kind === 'item-ref' ? [part.number] : []));

describe('splitItemReferences', () => {
  it('keeps the surrounding text', () => {
    expect(splitItemReferences('詳細は#12と ITEM-003 を参照')).toEqual([
      { kind: 'text', text: '詳細は' },
      { kind: 'item-ref', number: 12, text: '#12' },
      { kind: 'text', text: 'と ' },
      { kind: 'item-ref', number: 3, text: 'ITEM-003' },
      { kind: 'text', text: ' を参照' },
    ]);
  });

  it.each([
    'a#1',
    '#1a',
    '##1',
    '/#1',
    '&#1;',
    '-#1',
    '_#1',
    '#1_',
    '#1-',
    '#0',
    'item-1',
    '#12345678901',
    'https://x/a?b=#1',
    'http://x/#1',
    '[#1](https://x)',
    '[x #2](/items/2)',
    '![#3](u)',
    '[[WIP] #12](https://x)',
  ])('ignores %s', (text) => {
    expect(numbers(text)).toEqual([]);
  });

  it('judges the excluded spans on the whole text but returns only the range', () => {
    const text = '[a](u) #4 [b #5](u)';
    expect(splitItemReferences(text, 10)).toEqual(
      [{ kind: 'text', text: '[b #5](u)' }].map((p) => ({
        ...p,
        text: text.slice(10),
      })),
    );
    expect(numbers(text)).toEqual([4]);
  });
});
