import { TestBed } from '@angular/core/testing';
import { Subject, of } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectSession } from './project-session';
import { ProjectVisibility } from './project-visibility';
import { ProjectVisibilityPanel } from './project-visibility-panel';

function setup(setProjectHidden = vi.fn((_id: number, _hidden: boolean): unknown => of({}))) {
  TestBed.configureTestingModule({
    imports: [ProjectVisibilityPanel],
    providers: [{ provide: Api, useValue: { setProjectHidden } }],
  });
  TestBed.inject(ProjectSession).projects.set([
    { id: 1, name: 'メイン', position: 0 },
    { id: 2, name: '次', position: 1 },
  ]);
  const visibility = TestBed.inject(ProjectVisibility);
  visibility.adopt([2]);
  const f = TestBed.createComponent(ProjectVisibilityPanel);
  document.body.appendChild(f.nativeElement);
  f.detectChanges();
  const el = f.nativeElement as HTMLElement;
  const boxes = () => Array.from(el.querySelectorAll('input'));
  return { f, el, boxes, visibility, setProjectHidden };
}

describe('ProjectVisibilityPanel', () => {
  it('checks the projects that are listed, and starts at the first box', () => {
    const { el, boxes } = setup();
    expect(Array.from(el.querySelectorAll('label')).map((l) => l.textContent?.trim())).toEqual([
      'メイン',
      '次',
    ]);
    expect(boxes().map((b) => b.checked)).toEqual([true, false]);
    expect(document.activeElement).toBe(boxes()[0]);
  });

  it('has a heading and a note, and does not move the open project to the top', () => {
    const { f, el } = setup();
    TestBed.inject(ProjectSession).activeId.set(2);
    f.detectChanges();
    expect(Array.from(el.querySelectorAll('label')).map((l) => l.textContent?.trim())).toEqual([
      'メイン',
      '次',
    ]);
    const group = el.querySelector('[role="group"]')!;
    const text = (attribute: string) =>
      el.querySelector(`#${group.getAttribute(attribute)}`)?.textContent;
    expect(text('aria-labelledby')).toContain('表示するプロジェクト');
    expect(text('aria-describedby')).toContain('外しても一覧に出ます');
  });

  it('saves each change', () => {
    const { f, boxes, setProjectHidden } = setup();
    boxes()[0].click();
    boxes()[1].click();
    f.detectChanges();
    expect(setProjectHidden.mock.calls).toEqual([
      [1, true],
      [2, false],
    ]);
    expect(boxes().map((b) => b.checked)).toEqual([false, true]);
  });

  it('puts the box back and tells why when the save fails, also when the project is gone', () => {
    const answer = new Subject<unknown>();
    const { f, el, boxes } = setup(vi.fn(() => answer));
    boxes()[0].click();
    f.detectChanges();
    expect(boxes()[0].checked).toBe(false);
    answer.error(new Error('保存できません'));
    f.detectChanges();
    expect(boxes()[0].checked).toBe(true);
    const message = () => el.querySelector('[role="alert"]')?.textContent?.trim();
    expect(message()).toBe('「メイン」を変更できませんでした。保存できません');
    TestBed.inject(ProjectSession).projects.update((list) => list.slice(1));
    f.detectChanges();
    expect(message()).toContain('「メイン」');
  });

  it('shows the message once, also when the save fails after closing', () => {
    const answer = new Subject<unknown>();
    const { f, boxes } = setup(vi.fn(() => answer));
    const alertAgain = () => {
      const again = TestBed.createComponent(ProjectVisibilityPanel);
      again.detectChanges();
      const text = again.nativeElement.querySelector('[role="alert"]')?.textContent ?? '';
      again.destroy();
      return text;
    };
    boxes()[0].click();
    f.destroy();
    answer.error(new Error('保存できません'));
    expect(alertAgain()).toContain('保存できません');
    expect(alertAgain()).toBe('');
  });

  it('loads the list again when it opens and when a save fails, also after closing', () => {
    const recheck = vi.spyOn(ProjectSession.prototype, 'recheck');
    const answer = new Subject<unknown>();
    const { f, boxes } = setup(vi.fn(() => answer));
    expect(recheck).toHaveBeenCalledTimes(1);
    boxes()[0].click();
    f.destroy();
    expect(recheck).toHaveBeenCalledTimes(1);
    answer.error(new Error('保存できません'));
    expect(recheck).toHaveBeenCalledTimes(2);
    recheck.mockRestore();
  });

  it('asks to be closed with the button', () => {
    const { f, el } = setup();
    const closed = vi.fn();
    f.componentInstance.closed.subscribe(closed);
    el.querySelector('button')!.click();
    expect(closed).toHaveBeenCalledTimes(1);
  });
});
