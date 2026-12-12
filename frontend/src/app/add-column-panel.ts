import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';

/** The "new column" form of the board's dialog. The board owns the form and submits it. */
@Component({
  selector: 'app-add-column-panel',
  imports: [ReactiveFormsModule],
  changeDetection: ChangeDetectionStrategy.Eager,
  templateUrl: './add-column-panel.html',
  styles: ':host { display: contents; }',
})
export class AddColumnPanel {
  readonly form = input.required<FormGroup<{ name: FormControl<string> }>>();
  readonly error = input('');
  readonly saving = input(false);
  readonly submitted = output<void>();
}
