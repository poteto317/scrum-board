import {
  Directive,
  ElementRef,
  inject,
  input,
  output,
  Signal,
  WritableSignal,
} from '@angular/core';
import { computeAutoScrollDelta, computeDropSlot, targetColumnIndex } from './column-order';
import { Column } from './models';

export type ColumnMove = { fromIndex: number; toIndex: number; focusColumnId?: number };

/**
 * Column reordering by HTML drag and drop and by the arrow keys. Put it on the element that
 * scrolls the columns sideways; the column headings call start, end and keydown.
 * Each column below it needs the class `.kanban-column` (where a column is dropped), and a button
 * that must not start a drag needs `.icon-button`.
 */
@Directive({
  selector: '[appColumnDrag]',
  exportAs: 'appColumnDrag',
  host: {
    '(dragover)': 'over($event)',
    '(dragleave)': 'leave($event)',
    '(drop)': 'drop($event)',
  },
})
export class ColumnDragDirective {
  /** The signals themselves: an event between a change and its rendering reads the current value. */
  readonly columns = input.required<Signal<readonly Column[]>>({ alias: 'appColumnDrag' });
  readonly canReorder = input.required<Signal<boolean>>();
  readonly draggingColumnId = input.required<WritableSignal<number | null>>();
  readonly dropSlot = input.required<WritableSignal<number | null>>();
  readonly moved = output<ColumnMove>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  start(event: DragEvent, column: Column, columnEl: HTMLElement) {
    const target = event.target instanceof Element ? event.target : null;
    if (!this.canReorder()() || !target || target.closest('.icon-button')) {
      event.preventDefault();
      return;
    }
    this.draggingColumnId().set(column.id);
    this.dropSlot().set(null);
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData('text/plain', String(column.id));
      const rect = columnEl.getBoundingClientRect();
      event.dataTransfer.setDragImage?.(
        columnEl,
        Math.max(0, event.clientX - rect.left),
        Math.max(0, event.clientY - rect.top),
      );
    }
  }

  end() {
    this.reset();
  }

  keydown(event: KeyboardEvent, columnIndex: number) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    const columns = this.columns()();
    if (!this.canReorder()() || columnIndex < 0 || columnIndex >= columns.length) return;
    const toIndex = event.key === 'ArrowLeft' ? columnIndex - 1 : columnIndex + 1;
    if (toIndex < 0 || toIndex >= columns.length) return;
    event.preventDefault();
    this.moved.emit({ fromIndex: columnIndex, toIndex, focusColumnId: columns[columnIndex].id });
  }

  over(event: DragEvent) {
    const draggingId = this.draggingColumnId()();
    if (draggingId === null) return;
    event.preventDefault();
    if (event.dataTransfer) {
      event.dataTransfer.dropEffect = 'move';
    }
    const scrollRect = this.host.getBoundingClientRect();
    const delta = computeAutoScrollDelta(event.clientX, scrollRect.left, scrollRect.right);
    if (delta !== 0) this.host.scrollLeft += delta;
    const slot = this.slotAt(event.clientX);
    if (slot === null) return;
    const columns = this.columns()();
    const fromIndex = columns.findIndex((c) => c.id === draggingId);
    const targetIndex = targetColumnIndex(fromIndex, slot, columns.length);
    this.dropSlot().set(targetIndex === null ? null : slot);
  }

  leave(event: DragEvent) {
    if (!this.host.contains(event.relatedTarget as Node | null)) {
      this.dropSlot().set(null);
    }
  }

  drop(event: DragEvent) {
    const draggingId = this.draggingColumnId()();
    if (draggingId === null) return;
    event.preventDefault();
    const slot = this.dropSlot()() ?? this.slotAt(event.clientX);
    this.reset();
    if (slot === null || !this.canReorder()()) return;
    const columns = this.columns()();
    const fromIndex = columns.findIndex((c) => c.id === draggingId);
    const toIndex = targetColumnIndex(fromIndex, slot, columns.length);
    if (toIndex !== null) {
      this.moved.emit({ fromIndex, toIndex });
    }
  }

  private slotAt(clientX: number): number | null {
    const bounds = Array.from(this.host.querySelectorAll<HTMLElement>('.kanban-column')).map(
      (el) => {
        const rect = el.getBoundingClientRect();
        return { left: rect.left, width: rect.width };
      },
    );
    return computeDropSlot(clientX, bounds);
  }

  private reset() {
    this.draggingColumnId().set(null);
    this.dropSlot().set(null);
  }
}
