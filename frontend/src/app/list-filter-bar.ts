import { CommonModule } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { isDoneColumnName } from './column-role';
import { labelBadgeVars } from './label';
import { LabelManagerDialog } from './label-manager-dialog';
import { LabelsSession } from './labels-session';
import { ListFilterView, appliedListFilter, shownStatusIds } from './list-filter';
import { ListFilterSession } from './list-filter-session';
import { Column } from './models';

export type StatusPillTone = 'doing' | 'review' | 'done' | 'default';

export function statusPillTone(name: string): StatusPillTone {
  if (name === 'Doing') return 'doing';
  if (name === 'Review') return 'review';
  if (isDoneColumnName(name)) return 'done';
  return 'default';
}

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

  /** The selected (shown) columns: all of them without a filter. */
  shownStatusIds(): number[] {
    return shownStatusIds(this.session.filter(this.view()).statusIds, this.columnIds());
  }

  isStatusShown(columnId: number): boolean {
    return this.shownStatusIds().includes(columnId);
  }

  toggleStatus(columnId: number): void {
    this.session.setStatusShown(
      this.view(),
      this.columnIds(),
      columnId,
      !this.isStatusShown(columnId),
    );
  }

  readonly statusPillTone = statusPillTone;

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
