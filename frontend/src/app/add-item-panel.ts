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
import { Trial } from './trial';

/**
 * The "new item" part of the board's and the backlog's dialogs: the template select and the form.
 * The screen owns the form, the attachments and the labels picked, and submits.
 */
@Component({
  selector: 'app-add-item-panel',
  imports: [ReactiveFormsModule, ItemTemplateCreatePanel, LabelPicker],
  changeDetection: ChangeDetectionStrategy.Eager,
  templateUrl: './add-item-panel.html',
  styles: ':host { display: contents; }',
})
export class AddItemPanel {
  /** Put before the ids of the template select, the title and the description. */
  readonly idPrefix = input.required<string>();
  readonly form =
    input.required<FormGroup<{ title: FormControl<string>; description: FormControl<string> }>>();
  readonly error = input.required<string>();
  /** The signal itself: the template select takes it as it is. */
  readonly saving = input.required<WritableSignal<boolean>>();
  readonly titleErrorArmed = input.required<boolean>();
  readonly attachmentAccept = input.required<string>();
  readonly pendingFiles = input.required<readonly File[]>();
  readonly pendingHint = input.required<string>();
  readonly pendingBusy = input.required<boolean>();
  readonly labelIds = input.required<number[]>();
  readonly labelNotice = input.required<string>();

  readonly submitted = output<void>();
  readonly templateApplied = output<{ title: string; description: string }>();
  readonly descriptionPaste = output<ClipboardEvent>();
  readonly filesSelected = output<Event>();
  readonly fileRemoved = output<number>();
  readonly labelIdsChange = output<number[]>();

  readonly labelsSession = inject(LabelsSession);
  protected readonly trial = inject(Trial);
}
