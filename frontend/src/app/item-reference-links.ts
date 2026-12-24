import { Signal, computed, inject } from '@angular/core';
import { toObservable, toSignal } from '@angular/core/rxjs-interop';
import { map, startWith, switchMap } from 'rxjs';
import { DescriptionViewBlock, itemReferenceNumbers } from './description-view';
import { itemAppPath } from './item-link';
import { formatItemNumber } from './item-number';
import { ItemTitleLookup } from './item-title-lookup';

export type ItemReferenceLink = { href: string; label: string };

/** Resolves the references in the blocks to links; null means "show the text as typed". */
export function injectItemReferenceLinks(
  projectId: Signal<number | undefined>,
  blocks: Signal<DescriptionViewBlock[]>,
): (number: number) => ItemReferenceLink | null {
  const titleLookup = inject(ItemTitleLookup);
  // "project:1,2" — changes only when the set of numbers to resolve does.
  const referenceKey = computed(() => {
    const project = projectId();
    const numbers = project ? itemReferenceNumbers(blocks()) : [];
    return numbers.length ? `${project}:${numbers.join(',')}` : '';
  });
  const resolved = toSignal(
    toObservable(referenceKey).pipe(
      switchMap((key) => {
        const [project, list] = key.split(':');
        const numbers = list ? list.split(',').map(Number) : [];
        return titleLookup.titles(Number(project), numbers).pipe(
          map((titles) => ({ key, titles })),
          startWith({ key, titles: new Map<number, string>() as ReadonlyMap<number, string> }),
        );
      }),
    ),
  );

  return (number) => {
    const current = resolved();
    // A result of an earlier project or text is never shown.
    if (!current || current.key !== referenceKey()) return null;
    const title = current.titles.get(number);
    if (title === undefined) return null;
    return {
      href: itemAppPath(number, projectId()),
      label: `${formatItemNumber(number)} · ${title}`,
    };
  };
}
