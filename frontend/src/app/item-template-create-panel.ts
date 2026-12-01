import { Component, WritableSignal, inject, input, output, ChangeDetectionStrategy } from '@angular/core';
import { ITEM_TEMPLATE_NONE_LABEL } from './item-template';
import { ItemTemplatesCreateSession } from './item-templates-create-session';

/** Template select for item-create dialogs (manage UI lives on /item-templates). */
@Component({
  selector: 'app-item-template-create-panel',
  imports: [],
  changeDetection: ChangeDetectionStrategy.Eager,
  templateUrl: './item-template-create-panel.html',
})
export class ItemTemplateCreatePanel {
  readonly selectId = input.required<string>();
  readonly busy = input(false);
  readonly saving = input.required<WritableSignal<boolean>>();
  readonly applied = output<{ title: string; description: string }>();

  readonly noneLabel = ITEM_TEMPLATE_NONE_LABEL;
  readonly session = inject(ItemTemplatesCreateSession);

  onSelect(raw: string) {
    this.session.onSelect(raw);
    this.applied.emit(this.session.appliedFields());
  }
}
