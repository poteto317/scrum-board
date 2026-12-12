import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  output,
  WritableSignal,
} from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { ItemTemplateCreatePanel } from './item-template-create-panel';
import { LabelPicker } from './label-picker';
import { LabelsSession } from './labels-session';

/**
 * The "new item" part of the board's dialog: the template select and the form. The board owns the
 * form, the attachments and the labels picked, and submits.
 */
@Component({
  selector: 'app-add-item-panel',
  imports: [ReactiveFormsModule, ItemTemplateCreatePanel, LabelPicker],
  changeDetection: ChangeDetectionStrategy.Eager,
  templateUrl: './add-item-panel.html',
  styles: ':host { display: contents; }',
})
export class AddItemPanel {
  readonly form =
    input.required<FormGroup<{ title: FormControl<string>; description: FormControl<string> }>>();
  readonly error = input('');
  /** The signal itself: the template select takes it as it is. */
  readonly saving = input.required<WritableSignal<boolean>>();
  readonly titleErrorArmed = input(false);
  readonly attachmentAccept = input.required<string>();
  readonly pendingFiles = input.required<readonly File[]>();
  readonly pendingHint = input('');
  readonly pendingBusy = input(false);
  readonly labelIds = input.required<number[]>();

  readonly submitted = output<void>();
  readonly templateApplied = output<{ title: string; description: string }>();
  readonly descriptionPaste = output<ClipboardEvent>();
  readonly filesSelected = output<Event>();
  readonly fileRemoved = output<number>();
  readonly labelIdsChange = output<number[]>();

  readonly labelsSession = inject(LabelsSession);
}
