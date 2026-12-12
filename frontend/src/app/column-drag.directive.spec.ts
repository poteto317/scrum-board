import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ColumnDragDirective, ColumnMove } from './column-drag.directive';

const columns = [
  { id: 1, name: 'Todo', position: 0 },
  { id: 2, name: 'Doing', position: 1 },
];

@Component({
  imports: [ColumnDragDirective],
  template: `<div
    [appColumnDrag]="columns"
    [canReorder]="canReorder"
    [draggingColumnId]="draggingColumnId"
    [dropSlot]="dropSlot"
    (moved)="moves.push($event)"
  >
    <span></span>
  </div>`,
})
class Host {
  readonly columns = signal(columns);
  readonly canReorder = signal(true);
  readonly draggingColumnId = signal<number | null>(null);
  readonly dropSlot = signal<number | null>(null);
  moves: ColumnMove[] = [];
}

function setup(canReorder = true) {
  const f = TestBed.createComponent(Host);
  f.componentInstance.canReorder.set(canReorder);
  f.detectChanges();
  const drag = f.debugElement.children[0].injector.get(ColumnDragDirective);
  return { host: f.componentInstance, drag };
}

const key = (name: string) => ({ key: name, preventDefault: vi.fn() }) as unknown as KeyboardEvent;

describe('ColumnDragDirective', () => {
  it('does not start when the columns cannot be reordered', () => {
    const { host, drag } = setup(false);
    const preventDefault = vi.fn();
    const el = document.createElement('div');
    drag.start({ target: el, preventDefault } as unknown as DragEvent, columns[0], el);
    expect(preventDefault).toHaveBeenCalled();
    expect(host.draggingColumnId()).toBeNull();
  });

  it('reads the value at the time of the event, before the view is rendered again', () => {
    const { host, drag } = setup();
    host.canReorder.set(false);
    drag.keydown(key('ArrowRight'), 0);
    expect(host.moves).toEqual([]);
  });

  it('asks to move a column with the arrow keys', () => {
    const { host, drag } = setup();
    drag.keydown(key('ArrowRight'), 0);
    expect(host.moves).toEqual([{ fromIndex: 0, toIndex: 1, focusColumnId: 1 }]);
  });

  it('ignores a move past the edge, other keys and an unknown column', () => {
    const { host, drag } = setup();
    drag.keydown(key('ArrowLeft'), 0);
    drag.keydown(key('ArrowRight'), 1);
    drag.keydown(key('ArrowDown'), 0);
    drag.keydown(key('ArrowRight'), 5);
    expect(host.moves).toEqual([]);
  });

  it('forgets the drop slot only when the drag leaves the element', () => {
    const f = TestBed.createComponent(Host);
    f.detectChanges();
    const el = f.nativeElement.querySelector('div') as HTMLElement;
    const leaveTo = (relatedTarget: Node | null) => {
      f.componentInstance.dropSlot.set(1);
      const event = new Event('dragleave');
      Object.defineProperty(event, 'relatedTarget', { value: relatedTarget });
      el.dispatchEvent(event);
      return f.componentInstance.dropSlot();
    };
    expect(leaveTo(el.querySelector('span'))).toBe(1);
    expect(leaveTo(document.body)).toBeNull();
    expect(leaveTo(null)).toBeNull();
  });
});
