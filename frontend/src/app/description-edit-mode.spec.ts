import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { DescriptionEditMode } from './description-edit-mode';

@Component({ template: '<input />' })
class Host {
  readonly mode = new DescriptionEditMode();
}

describe('DescriptionEditMode', () => {
  const outside: HTMLElement[] = [];
  const focusOutside = (html: string) => {
    const box = document.createElement('div');
    box.innerHTML = html;
    document.body.append(box);
    outside.push(box);
    box.querySelector('input')!.focus();
  };
  const mount = () => {
    const f = TestBed.createComponent(Host);
    f.detectChanges();
    return { f, mode: f.componentInstance.mode };
  };
  const pointer = (type: string) =>
    document.body.dispatchEvent(new PointerEvent(type, { bubbles: true }));

  beforeEach(() => vi.useFakeTimers());
  afterEach(() => {
    vi.useRealTimers();
    outside.splice(0).forEach((el) => el.remove());
    TestBed.resetTestingModule();
  });

  it('begins and ends', () => {
    const { mode } = mount();
    expect(mode.editing()).toBe(false);
    mode.begin();
    expect(mode.editing()).toBe(true);
    mode.end();
    expect(mode.editing()).toBe(false);
  });

  it('ends in the next task when focus is outside', () => {
    const { mode } = mount();
    mode.begin();
    focusOutside('<input />');
    mode.leaveIfUnfocused();
    expect(mode.editing()).toBe(true);
    vi.runAllTimers();
    expect(mode.editing()).toBe(false);
  });

  it('keeps editing while focus is inside', () => {
    const { f, mode } = mount();
    mode.begin();
    f.nativeElement.querySelector('input').focus();
    mode.leaveIfUnfocused();
    vi.runAllTimers();
    expect(mode.editing()).toBe(true);
  });

  it('keeps editing while focus is in the link dialog', () => {
    const { mode } = mount();
    mode.begin();
    focusOutside('<div class="description-link-dialog"><input /></div>');
    mode.leaveIfUnfocused();
    vi.runAllTimers();
    expect(mode.editing()).toBe(true);
  });

  it.each(['pointerup', 'pointercancel'])('waits for %s while the pointer is held', (release) => {
    const { mode } = mount();
    mode.begin();
    pointer('pointerdown');
    mode.leaveIfUnfocused();
    vi.runAllTimers();
    expect(mode.editing()).toBe(true);
    pointer(release);
    expect(mode.editing()).toBe(true);
    vi.runAllTimers();
    expect(mode.editing()).toBe(false);
  });

  it('forgets a pending check when editing begins again', () => {
    const { mode } = mount();
    mode.begin();
    mode.leaveIfUnfocused();
    mode.begin();
    vi.runAllTimers();
    expect(mode.editing()).toBe(true);
  });

  it('leaves no timer or listener after destroy', () => {
    const { f, mode } = mount();
    mode.begin();
    pointer('pointerdown');
    mode.leaveIfUnfocused();
    f.destroy();
    pointer('pointerup');
    expect(vi.getTimerCount()).toBe(0);
  });
});
