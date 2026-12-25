import { TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';
import { describe, expect, it, vi } from 'vitest';
import { Api } from './api';
import { ProjectVisibility } from './project-visibility';

const project = (id: number) => ({ id, name: `P${id}` });

function setup() {
  const answers: Subject<unknown>[] = [];
  const setProjectHidden = vi.fn((_id: number, _hidden: boolean) => {
    const answer = new Subject<unknown>();
    answers.push(answer);
    return answer;
  });
  TestBed.configureTestingModule({
    providers: [{ provide: Api, useValue: { setProjectHidden } }],
  });
  const visibility = TestBed.inject(ProjectVisibility);
  const hidden = () => [...visibility.hiddenIds()].sort((a, b) => a - b);
  const succeed = (i: number) => {
    answers[i].next({});
    answers[i].complete();
  };
  const fail = (i: number) => answers[i].error(new Error('保存できません'));
  return { visibility, hidden, setProjectHidden, succeed, fail };
}

describe('ProjectVisibility', () => {
  it('shows a change at once and keeps it after the save', () => {
    const { visibility, hidden, setProjectHidden, succeed } = setup();
    visibility.adopt([3]);
    visibility.setHidden(project(2), true);
    expect(hidden()).toEqual([2, 3]);
    expect(setProjectHidden).toHaveBeenCalledWith(2, true);
    succeed(0);
    expect(hidden()).toEqual([2, 3]);
    visibility.setHidden(project(3), false);
    succeed(1);
    expect(hidden()).toEqual([2]);
  });

  it('takes back only the change that failed', () => {
    const { visibility, hidden, succeed, fail } = setup();
    visibility.adopt([3]);
    visibility.setHidden(project(2), true);
    visibility.setHidden(project(3), false);
    fail(0);
    expect(hidden()).toEqual([]);
    expect(visibility.failure()).toEqual({ name: 'P2', message: '保存できません' });
    succeed(1);
    expect(hidden()).toEqual([]);
  });

  it('sends the changes one after the other, so that the last one stays', () => {
    const { visibility, hidden, setProjectHidden, succeed, fail } = setup();
    visibility.setHidden(project(2), true);
    visibility.setHidden(project(2), false);
    expect(setProjectHidden).toHaveBeenCalledTimes(1);
    expect(hidden()).toEqual([]);
    succeed(0);
    expect(setProjectHidden).toHaveBeenLastCalledWith(2, false);
    expect(hidden()).toEqual([]);
    fail(1);
    // The server still has the first change.
    expect(hidden()).toEqual([2]);
  });

  it('drops the message with the next change', () => {
    const { visibility, fail } = setup();
    visibility.setHidden(project(2), true);
    fail(0);
    visibility.setHidden(project(2), true);
    expect(visibility.failure()).toBeNull();
  });

  it('keeps an unsaved change over a list loaded meanwhile', () => {
    const { visibility, hidden } = setup();
    visibility.setHidden(project(2), true);
    visibility.adopt([3]);
    expect(hidden()).toEqual([2, 3]);
  });

  it('forgets the user: sends nothing that waits and ignores a late answer', () => {
    const { visibility, hidden, setProjectHidden, succeed } = setup();
    visibility.adopt([3]);
    visibility.setHidden(project(2), true);
    visibility.setHidden(project(4), true);
    visibility.clear();
    expect(hidden()).toEqual([]);
    expect(setProjectHidden).toHaveBeenCalledTimes(1);
    // The next user does not have to wait for the old request.
    visibility.setHidden(project(5), true);
    expect(setProjectHidden).toHaveBeenLastCalledWith(5, true);
    succeed(0);
    expect(hidden()).toEqual([5]);
    succeed(1);
    expect(hidden()).toEqual([5]);
  });

  it('shows no message of the former user', () => {
    const { visibility, fail } = setup();
    visibility.setHidden(project(2), true);
    fail(0);
    visibility.clear();
    expect(visibility.failure()).toBeNull();
  });
});
