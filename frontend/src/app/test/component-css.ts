export type CascadedValue = (selector: string, property: string, media?: string) => string;

/**
 * Reads the CSS of the component whose template has `element`. The returned function gives the value
 * a selector ends up with: the later rule wins, so it fits selectors of the same strength only.
 * Rules inside `@media` count only for the exact condition passed as `media`.
 * jsdom has no layout, so this guards the rules, not how the page looks.
 */
export function componentCss(element: Element): CascadedValue {
  const scope = element.getAttributeNames().find((name) => name.startsWith('_ngcontent-'));
  if (!scope) throw new Error('the element has no component scope attribute');
  const rules = Array.from(document.querySelectorAll('style'))
    .filter((style) => (style.textContent ?? '').includes(`[${scope}]`))
    .flatMap((style) => Array.from(style.sheet!.cssRules));
  return (selector, property, media) => {
    const active = rules.flatMap((rule) => {
      if (!(rule instanceof CSSMediaRule)) return [rule];
      return rule.media.mediaText === media ? Array.from(rule.cssRules) : [];
    });
    let value = '';
    for (const rule of active) {
      if (!(rule instanceof CSSStyleRule)) continue;
      const selectors = rule.selectorText.replaceAll(`[${scope}]`, '').split(/\s*,\s*/);
      if (selectors.includes(selector)) value = rule.style.getPropertyValue(property) || value;
    }
    return value;
  };
}
