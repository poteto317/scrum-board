/** Pure helpers for scripts/check-dialog-modal-open-css.mjs (no I/O, unit-tested in css-contract.test.mjs). */

/** Remove `/* … *\/` comments so a commented-out declaration cannot satisfy a contract. */
export function stripCssComments(css) {
  return css.replace(/\/\*[\s\S]*?\*\//g, '');
}

const SIDES = ['top', 'right', 'bottom', 'left'];

function escapeRegExp(text) {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** `a , b` / `a,b` / `a,\n b` → one comparable key. */
function selectorPattern(selector) {
  return selector
    .split(',')
    .map((part) => escapeRegExp(part.trim()))
    .join('\\s*,\\s*');
}

/** `0`, `0px`, `0.0rem`, `+0em` … */
function isZeroLength(value) {
  return typeof value === 'string' && /^[+-]?0*\.?0*(?:px|em|rem|%|vw|vh|ch|ex)?$/.test(value) && /0/.test(value);
}

/** Sides left at 0 after applying `margin` / `margin-*` declarations in source order. */
function applyMarginDeclarations(block, sides) {
  for (const decl of block.matchAll(/(?:^|[;\s])(margin(?:-(?:top|right|bottom|left))?)\s*:\s*([^;]+?)\s*(?:;|$)/g)) {
    const [, prop, rawValue] = decl;
    const value = rawValue.replace(/\s*!important\s*$/i, '').trim();
    if (prop === 'margin') {
      const tokens = value.split(/\s+/);
      const four =
        tokens.length === 1 ? [tokens[0], tokens[0], tokens[0], tokens[0]]
        : tokens.length === 2 ? [tokens[0], tokens[1], tokens[0], tokens[1]]
        : tokens.length === 3 ? [tokens[0], tokens[1], tokens[2], tokens[1]]
        : tokens.slice(0, 4);
      SIDES.forEach((side, i) => (sides[side] = four[i]));
    } else {
      sides[prop.slice('margin-'.length)] = value;
    }
  }
}

/**
 * True when the rule whose selector list is exactly `selector` ends up with margin 0 on all four sides
 * (later declarations win, longhands are honoured, `!important` is ignored). False when absent or non-zero.
 * Text-level only: it cannot see the cascade across files.
 */
export function marginIsResetByRule(css, selector) {
  const rule = new RegExp(`(?<=^|[{}])\\s*${selectorPattern(selector)}\\s*\\{([^}]*)\\}`, 'g');
  const sides = {};
  let found = false;
  for (const match of stripCssComments(css).matchAll(rule)) {
    found = true;
    applyMarginDeclarations(match[1], sides);
  }
  return found && SIDES.every((side) => isZeroLength(sides[side]));
}
