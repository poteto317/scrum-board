import {
  displayLabel,
  parseRelatedDraft,
  sameRelatedItem,
} from './related-item';

describe('related-item helpers', () => {
  it('parses card numbers and http(s) URLs', () => {
    expect(parseRelatedDraft(' 12 ')).toEqual({ kind: 'item', number: 12 });
    expect(parseRelatedDraft('https://example.com/a')).toEqual({
      kind: 'url',
      url: 'https://example.com/a',
    });
    expect(parseRelatedDraft('0')).toEqual({ kind: 'invalid' });
    expect(parseRelatedDraft('ftp://x')).toEqual({ kind: 'invalid' });
    expect(parseRelatedDraft('not a url')).toEqual({ kind: 'invalid' });
  });

  it('displayLabel prefers label then title/host', () => {
    expect(displayLabel({ kind: 'item', number: 3, title: 'Hello', label: 'L' })).toBe('L');
    expect(displayLabel({ kind: 'item', number: 3, title: 'Hello', label: '' })).toBe('Hello');
    expect(displayLabel({ kind: 'item', number: 3 })).toBe('ITEM-003');
    expect(displayLabel({ kind: 'url', url: 'https://docs.example.com/path' })).toBe(
      'docs.example.com',
    );
  });

  it('compares items by identity', () => {
    expect(
      sameRelatedItem({ kind: 'item', number: 1 }, { kind: 'item', number: 1, title: 'x' }),
    ).toBe(true);
    expect(
      sameRelatedItem(
        { kind: 'item', number: 1, projectId: 1 },
        { kind: 'item', number: 1, projectId: 2 },
      ),
    ).toBe(false);
    expect(
      sameRelatedItem(
        { kind: 'url', url: 'https://a.com' },
        { kind: 'url', url: 'https://b.com' },
      ),
    ).toBe(false);
  });
});
