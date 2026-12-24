import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterNextRender,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';

/** Shown in place of a screen that needs a project while the user has none. */
@Component({
  selector: 'app-no-project',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <main>
      <div class="state-panel">
        <h1 #heading tabindex="-1">プロジェクトがありません。</h1>
        <a routerLink="/projects">プロジェクトを追加する</a>
      </div>
    </main>
  `,
  styles: `
    h1 {
      margin: 0;
      font: inherit;
    }
    h1:focus {
      outline: none;
    }
  `,
})
export class NoProject {
  private readonly heading = viewChild.required<ElementRef<HTMLElement>>('heading');

  constructor() {
    afterNextRender(() => {
      // The screen it replaces took the focus with it. Moving it here also gets the heading read out.
      const focused = document.activeElement;
      if (!focused || focused === document.body) this.heading().nativeElement.focus();
    });
  }
}
