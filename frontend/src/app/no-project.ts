import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';

/** Shown in place of a screen that needs a project while the user has none. */
@Component({
  selector: 'app-no-project',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <main>
      <div class="state-panel">
        <h1>プロジェクトがありません。</h1>
        <a routerLink="/projects">プロジェクトを追加する</a>
      </div>
    </main>
  `,
  styles: `
    h1 {
      margin: 0;
      font: inherit;
    }
  `,
})
export class NoProject {}
