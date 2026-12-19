import {
  afterNextRender,
  Component,
  ElementRef,
  inject,
  Injector,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { RecentPages } from './recent-pages';

@Component({
  selector: 'app-sidebar-history-menu',
  host: {
    '(document:click)': 'dismissOutside($event)',
    '(document:contextmenu)': 'dismissOutside($event)',
    '(window:resize)': 'close()',
  },
  template: `
    @if (opened()) {
      <button
        #action
        type="button"
        class="sidebar-history-action"
        (click)="toggle()"
        (keydown.escape)="close(true)"
        (blur)="close()"
      >最近開いたページを{{ recent.enabled() ? '非表示にする' : '表示する' }}</button>
    }
  `,
  styles: `
    .sidebar-history-action {
      position: fixed;
      z-index: 100;
      max-width: calc(100vw - 16px);
      padding: 10px 14px;
      background: var(--paper);
      color: var(--ink);
      border: 1px solid var(--line);
      border-radius: 8px;
      box-shadow: 0 4px 18px #0002;
      font-size: 13px;
    }
    .sidebar-history-action:hover { background: #eef1ea; }
  `,
})
export class SidebarHistoryMenu {
  protected readonly recent = inject(RecentPages);
  private readonly injector = inject(Injector);
  private readonly action = viewChild<ElementRef<HTMLButtonElement>>('action');
  protected readonly opened = signal(false);
  private previous: HTMLElement | null = null;

  constructor() {
    inject(Router).events.pipe(takeUntilDestroyed()).subscribe((event) => {
      if (event instanceof NavigationEnd) this.close();
    });
  }

  open(event: MouseEvent) {
    if (event.defaultPrevented || !(event.target instanceof Element)) return;
    if (event.target.closest('a, input, textarea, [contenteditable]')) return;
    event.preventDefault();
    if (!this.opened()) {
      this.previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    }
    this.opened.set(true);
    afterNextRender(() => {
      const button = this.action()?.nativeElement;
      if (!button) return;
      button.style.left = Math.max(8, Math.min(event.clientX, innerWidth - button.offsetWidth - 8)) + 'px';
      button.style.top = Math.max(8, Math.min(event.clientY, innerHeight - button.offsetHeight - 8)) + 'px';
      button.focus({ preventScroll: true });
    }, { injector: this.injector });
  }

  protected dismissOutside(event: MouseEvent) {
    if (!this.opened() || event.target === this.action()?.nativeElement) return;
    if (event.type === 'contextmenu' && event.defaultPrevented) return;
    this.close();
  }

  protected toggle() {
    this.recent.setEnabled(!this.recent.enabled());
    this.close(true);
  }

  protected close(restore = false) {
    this.opened.set(false);
    const previous = this.previous;
    this.previous = null;
    if (restore) previous?.focus({ preventScroll: true });
  }
}
