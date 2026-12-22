export type ItemReferencePart =
  { kind: 'text'; text: string } | { kind: 'item-ref'; number: number; text: string };

/** Link and image markup (whether or not it resolves) and bare URLs never hold a reference. */
const EXCLUDED = /!?\[(?:[^[\]\n]|\[[^[\]\n]*\])*\]\([^)\n]*\)|https?:\/\/\S+/g;
const REFERENCE = /(?<![A-Za-z0-9_#/&-])(?:#|ITEM-)(\d{1,10})(?![A-Za-z0-9_-])/g;

/** Splits `text.slice(from, to)` into plain text and `#12` / `ITEM-012` references. */
export function splitItemReferences(text: string, from = 0, to = text.length): ItemReferencePart[] {
  const excluded = [...text.matchAll(EXCLUDED)].map((m) => [m.index, m.index + m[0].length]);
  const parts: ItemReferencePart[] = [];
  let start = from;
  const pushText = (end: number) => {
    if (end > start) parts.push({ kind: 'text', text: text.slice(start, end) });
  };
  for (const match of text.matchAll(REFERENCE)) {
    const at = match.index;
    const end = at + match[0].length;
    const number = Number(match[1]);
    if (at < from || end > to || number < 1) continue;
    if (excluded.some(([a, b]) => at < b && end > a)) continue;
    pushText(at);
    parts.push({ kind: 'item-ref', number, text: match[0] });
    start = end;
  }
  pushText(to);
  return parts;
}
