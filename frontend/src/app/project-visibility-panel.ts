import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  afterNextRender,
  inject,
  output,
} from '@angular/core';
import { ProjectSession } from './project-session';
import { ProjectVisibility } from './project-visibility';

/** Check boxes for the projects that the project menu in the header lists. Each change is saved at once. */
@Component({
  selector: 'app-project-visibility-panel',
  templateUrl: './project-visibility-panel.html',
  styleUrl: './project-visibility-panel.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProjectVisibilityPanel {
  private readonly session = inject(ProjectSession);
  readonly projects = this.session.projects;
  readonly visibility = inject(ProjectVisibility);
  readonly closed = output<void>();

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    // Another tab or device may have changed the choice.
    this.session.recheck();
    // Seen now. One that comes after closing waits for the next time.
    inject(DestroyRef).onDestroy(() => this.visibility.dismissFailure());
    afterNextRender(() => host.querySelector('input')?.focus());
  }
}
