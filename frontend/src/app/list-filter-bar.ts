import { CommonModule } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { labelBadgeVars } from './label';
import { LabelManagerDialog } from './label-manager-dialog';
import { LabelsSession } from './labels-session';
import { ListFilterView, appliedListFilter, shownStatusIds } from './list-filter';
import { ListFilterSession } from './list-filter-session';
import { Column } from './models';

@Component({
  selector: 'app-list-filter-bar',
  standalone: true,
  imports: [CommonModule, LabelManagerDialog],
  templateUrl: './list-filter-bar.html',
  styleUrl: './list-filter-bar.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ListFilterBar {
  readonly view = input.required<ListFilterView>();
  readonly columns = input<Column[]>([]);
  readonly countLabel = input('');
  readonly managingLabelsChange = output<boolean>();

  readonly session = inject(ListFilterSession);
  readonly labelsSession = inject(LabelsSession);
  readonly managingLabels = signal(false);

  /** The ticked columns, which are the ones shown: all of them without a filter. */
  shownStatusIds(): number[] {
    return shownStatusIds(this.session.filter(this.view()).statusIds, this.columnIds());
  }

  onStatusChange(box: HTMLInputElement, columnId: number): void {
    this.session.setStatusShown(this.view(), this.columnIds(), columnId, box.checked);
    // Unticking the last one shows everything: the bound value stays true, so Angular does not write it again.
    box.checked = this.shownStatusIds().includes(columnId);
  }

  private columnIds(): number[] {
    return this.columns().map((c) => c.id);
  }

  selectedLabelIds(): number[] {
    return appliedListFilter(
      this.session.filter(this.view()),
      this.columnIds(),
      this.labelsSession.knownLabelIds(),
    ).labelIds;
  }

  labelVars(color: string): Record<string, string> {
    return labelBadgeVars(color);
  }

  clear(): void {
    this.session.clear(this.view());
  }

  setManagingLabels(open: boolean): void {
    this.managingLabels.set(open);
    this.managingLabelsChange.emit(open);
  }
}
