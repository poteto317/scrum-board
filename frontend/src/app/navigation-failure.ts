import { DOCUMENT } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationError, NavigationStart, Router } from '@angular/router';
import { NAVIGATE_OUT } from './navigate-out';

interface Failure {
  id: number;
  url: string;
  focused: Element | null;
}

/**
 * Says that a page could not be opened. After a deploy the files of the pages have new names, so a tab
 * that was open before cannot load the pages it has not shown yet; a full page load gets the new ones.
 * It waits for the user, because the load drops what is typed but not saved.
 */
@Component({
  selector: 'app-navigation-failure',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './navigation-failure.html',
  styleUrl: './navigation-failure.css',
})
export class NavigationFailure {
  private readonly navigateOut = inject(NAVIGATE_OUT);
  private readonly document = inject(DOCUMENT);
  /** At most one. A list, so that each failure makes a new alert, which is read again. */
  protected readonly failures = signal<Failure[]>([]);

  constructor() {
    inject(Router)
      .events.pipe(takeUntilDestroyed())
      .subscribe((event) => {
        if (event instanceof NavigationStart) this.failures.set([]);
        if (event instanceof NavigationError) {
          this.failures.set([
            { id: event.id, url: event.url, focused: this.document.activeElement },
          ]);
        }
      });
  }

  protected reopen(failure: Failure) {
    this.navigateOut(failure.url);
  }

  protected close(failure: Failure) {
    this.failures.set([]);
    if (failure.focused instanceof HTMLElement) failure.focused.focus({ preventScroll: true });
  }
}
