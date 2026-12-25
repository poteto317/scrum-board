import { DOCUMENT } from '@angular/common';
import { DestroyRef, ElementRef, inject } from '@angular/core';

/** ヘッダーのすぐ下に貼り付く帯の見た目 */
export const HEADER_BAND_STYLES = `
  :host {
    position: sticky;
    top: var(--app-bar-height);
    z-index: 4;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 4px 16px;
    padding: 6px 10px;
    border-bottom: 1px solid var(--line);
    background: #e9ede7;
    font-size: 13px;
  }
`;

/**
 * AI チャットのドックなどが、ヘッダーと帯の下から始まるようにする。帯の部品のコンストラクターで呼ぶ。
 * 帯が同時に 2 つ出ることは無い（お試しの人に招待は届かない）。
 */
export function addBandToHeaderHeight(): void {
  const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  const root = inject(DOCUMENT).documentElement.style;
  const observer = new ResizeObserver(() =>
    root.setProperty('--app-header-height', `calc(var(--app-bar-height) + ${host.offsetHeight}px)`),
  );
  observer.observe(host);
  inject(DestroyRef).onDestroy(() => {
    observer.disconnect();
    root.removeProperty('--app-header-height');
  });
}
