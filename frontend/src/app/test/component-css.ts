export type CascadedValue = (selector: string, property: string, media?: string) => string;

function componentRules(scopeAttr: string): CSSRule[] {
  return Array.from(document.querySelectorAll('style'))
    .filter((style) => (style.textContent ?? '').includes(`[${scopeAttr}]`))
    .flatMap((style) => Array.from(style.sheet?.cssRules ?? []));
}

function activeStyleRules(rules: CSSRule[], media?: string): CSSStyleRule[] {
  return rules
    .flatMap((rule) => {
      if (!(rule instanceof CSSMediaRule)) return [rule];
      return rule.media.mediaText === media ? Array.from(rule.cssRules) : [];
    })
    .filter((rule): rule is CSSStyleRule => rule instanceof CSSStyleRule);
}

function matchesRule(rule: CSSStyleRule, matches: (selector: string) => boolean): boolean {
  return rule.selectorText.split(/\s*,\s*/).some(matches);
}

function cascadedValue(
  rules: CSSStyleRule[],
  matches: (selector: string) => boolean,
  property: string,
): string {
  let value = '';
  for (const rule of rules) {
    if (matchesRule(rule, matches)) value = rule.style.getPropertyValue(property) || value;
  }
  return value;
}

/**
 * Reads the CSS of the component whose template has `element`. The returned function gives the value
 * a selector ends up with: the later rule wins, so it fits selectors of the same strength only.
 * Rules inside `@media` count only for the exact condition passed as `media`.
 * jsdom has no layout, so this guards the rules, not how the page looks.
 */
export function componentCss(element: Element): CascadedValue {
  const scope = element.getAttributeNames().find((name) => name.startsWith('_ngcontent-'));
  if (!scope) throw new Error('the element has no component scope attribute');
  const rules = componentRules(scope);
  return (selector, property, media) =>
    cascadedValue(
      activeStyleRules(rules, media),
      (candidate) => candidate.replaceAll(`[${scope}]`, '') === selector,
      property,
    );
}

/**
 * Reads the `:host` CSS declarations of the component rendered on `element`.
 * Rules inside `@media` count only for the exact condition passed as `media`.
 * jsdom has no layout, so this guards the component's host rules rather than computed styles.
 */
export function hostCss(element: Element): (property: string, media?: string) => string {
  const hostAttr = element.getAttributeNames().find((name) => name.startsWith('_nghost-'));
  if (!hostAttr) throw new Error('the element has no component host attribute');
  const matcher = (candidate: string) => candidate === `[${hostAttr}]`;
  const rules = componentRules(hostAttr);
  const allStyleRules = rules
    .flatMap((rule) => (rule instanceof CSSMediaRule ? Array.from(rule.cssRules) : [rule]))
    .filter((rule): rule is CSSStyleRule => rule instanceof CSSStyleRule);
  if (!allStyleRules.some((rule) => matchesRule(rule, matcher))) {
    throw new Error(`no :host CSS rule found for [${hostAttr}]`);
  }
  return (property, media) => cascadedValue(activeStyleRules(rules, media), matcher, property);
}
