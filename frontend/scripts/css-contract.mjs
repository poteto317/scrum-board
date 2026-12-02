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

/** Declaration blocks (comments stripped) of every rule whose selector list is exactly `selector`, in source order. */
function ruleBodies(css, selector) {
  const rule = new RegExp(`(?<=^|[{}])\\s*${selectorPattern(selector)}\\s*\\{([^}]*)\\}`, 'g');
  return [...stripCssComments(css).matchAll(rule)].map((match) => match[1]);
}

/** `[property, value]` pairs of a declaration block in source order (`!important` stripped, value trimmed). */
function declarations(block) {
  return [...block.matchAll(/(?:^|[;\s])([a-z-]+)\s*:\s*([^;]+?)\s*(?:;|$)/g)].map(([, prop, value]) => [
    prop,
    value.replace(/\s*!important\s*$/i, '').trim(),
  ]);
}

/** Sides left at 0 after applying `margin` / `margin-*` declarations in source order. */
function applyMarginDeclarations(block, sides) {
  for (const [prop, value] of declarations(block)) {
    if (!/^margin(?:-(?:top|right|bottom|left))?$/.test(prop)) continue;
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
  const sides = {};
  const bodies = ruleBodies(css, selector);
  const found = bodies.length > 0;
  for (const body of bodies) applyMarginDeclarations(body, sides);
  return found && SIDES.every((side) => isZeroLength(sides[side]));
}

/**
 * True when the rule whose selector list is exactly `selector` ends up declaring `prop: value`
 * (later declarations win, `!important` is ignored, order-independent). Same text-level limits as marginIsResetByRule.
 */
export function ruleDeclares(css, selector, prop, value) {
  let final;
  for (const body of ruleBodies(css, selector)) {
    for (const [name, declared] of declarations(body)) {
      if (name === prop) final = declared;
    }
  }
  return final === value;
}
