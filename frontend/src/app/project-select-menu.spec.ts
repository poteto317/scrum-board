import { describe, expect, it } from 'vitest';
import {
  canOpenProjectMenu,
  moveProjectHighlight,
  resolveFilteredHighlightId,
} from './project-select-menu';

const main = { id: 1, name: 'メイン', position: 0 };
const next = { id: 2, name: '次', position: 1 };
const third = { id: 3, name: '三', position: 2 };

describe('resolveFilteredHighlightId', () => {
  it('returns null when filtered list is empty', () => {
    expect(resolveFilteredHighlightId([], 1)).toBeNull();
  });

  it('keeps current highlight when present and falls back to first match otherwise', () => {
    expect(resolveFilteredHighlightId([main, next, third], 2)).toBe(2);
    expect(resolveFilteredHighlightId([next, third], 1)).toBe(2);
    expect(resolveFilteredHighlightId([next, third], null)).toBe(2);
  });
});

describe('moveProjectHighlight', () => {
  const list = [third, main, next];

  it('moves down and wraps', () => {
    expect(moveProjectHighlight(list, third.id, 'down')).toBe(main.id);
    expect(moveProjectHighlight(list, next.id, 'down')).toBe(third.id);
  });

  it('moves up and wraps', () => {
    expect(moveProjectHighlight(list, third.id, 'up')).toBe(next.id);
  });
});

describe('canOpenProjectMenu', () => {
  it('requires an active project and idle chrome', () => {
    expect(
      canOpenProjectMenu({
        switching: false,
        modalOpen: false,
        saving: false,
        activeId: 1,
        projectCount: 2,
      }),
    ).toBe(true);
    expect(
      canOpenProjectMenu({
        switching: true,
        modalOpen: false,
        saving: false,
        activeId: 1,
        projectCount: 2,
      }),
    ).toBe(false);
  });
});
