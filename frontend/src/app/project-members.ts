import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  computed,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { EMPTY, Observable, Subject, catchError, finalize, map, merge, switchMap, tap } from 'rxjs';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { Api } from './api';
import { errorMessage } from './api-error';
import { AuthSession } from './auth-session';
import { Project, ProjectMember } from './models';
import { ProjectSession } from './project-session';
import { SentInvitations } from './sent-invitations';
import { Trial } from './trial';

/** The members of one project: the list, adding for admins, removing for those who may, and leaving. */
@Component({
  selector: 'app-project-members',
  imports: [ReactiveFormsModule, SentInvitations],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (error()) {
      <p class="form-error" role="alert">{{ error() }}</p>
    }
    @if (members(); as list) {
      <ul #list tabindex="-1" [attr.aria-label]="project().name + ' の参加者'">
        @for (member of list; track member.id) {
          <li>
            <span class="name">{{ member.displayName }}（{{ member.loginName }}）</span>
            @if (member.isCreator) {
              <span class="note">作成者</span>
            } @else if (member.id === auth.user()?.id) {
              <button type="button" class="secondary" [disabled]="busy()" (click)="leave(member)">
                このプロジェクトから抜ける
              </button>
            } @else if (project().canManage) {
              <button
                type="button"
                class="secondary"
                [disabled]="busy()"
                [attr.aria-label]="member.displayName + ' を参加者から外す'"
                (click)="remove(member)"
              >
                外す
              </button>
            }
          </li>
        } @empty {
          <li class="note">参加者はいません。</li>
        }
      </ul>
    } @else if (loading()) {
      <p class="note" role="status">参加者を読み込み中…</p>
    } @else {
      <button type="button" class="secondary" (click)="load()">再読み込み</button>
    }
    @if (project().canManage && auth.isAdmin()) {
      <form (submit)="$event.preventDefault(); add()">
        <label [attr.for]="inputId()">追加する人のログイン名</label>
        <div class="row">
          <input
            type="text"
            [id]="inputId()"
            [formControl]="loginName"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
          />
          <button type="submit" class="secondary" [disabled]="busy()">追加</button>
        </div>
      </form>
    }
    <p class="note" role="status">{{ notice() }}</p>
    @if (project().canManage && !trial.active()) {
      <app-sent-invitations
        [project]="project()"
        (changed)="reload$.next()"
        (emptied)="focusList()"
      />
    }
  `,
  styles: `
    :host {
      flex: 1 1 100%;
      /* 行のハンドル幅 + gap。名前の左端にそろえる */
      padding-left: calc(1.5rem + 0.75rem);
      display: grid;
      gap: 0.5rem;
      font-size: 0.85rem;
    }
    ul {
      list-style: none;
      margin: 0;
      padding: 0;
      display: grid;
      gap: 0.35rem;
    }
    li,
    .row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem;
    }
    .name {
      overflow-wrap: anywhere;
    }
    .note,
    label {
      margin: 0;
      color: var(--muted);
    }
    input {
      flex: 1 1 12rem;
      min-width: 0;
      font: inherit;
      color: var(--ink);
      padding: 0.35rem 0.5rem;
      border: 1px solid var(--line);
      border-radius: 6px;
      background: var(--paper);
    }
  `,
})
export class ProjectMembers {
  private readonly api = inject(Api);
  private readonly session = inject(ProjectSession);
  readonly auth = inject(AuthSession);
  protected readonly trial = inject(Trial);
  readonly project = input.required<Project>();
  /** The user left and cannot see the project any more, so this component is about to go away. */
  readonly left = output<void>();
  private readonly listElement = viewChild<ElementRef<HTMLElement>>('list');
  private readonly sent = viewChild(SentInvitations);

  readonly members = signal<ProjectMember[] | null>(null);
  readonly loading = signal(false);
  readonly saving = signal(false);
  readonly error = signal('');
  readonly notice = signal('');
  readonly loginName = new FormControl('', { nonNullable: true });
  readonly busy = computed(
    () => this.saving() || this.session.mutating() || this.session.switching(),
  );
  protected readonly inputId = computed(() => `project-member-${this.project().id}`);
  protected readonly reload$ = new Subject<void>();
  private readonly projectId = computed(() => this.project().id);

  constructor() {
    merge(toObservable(this.projectId), this.reload$)
      .pipe(
        switchMap(() => this.fetchMembers()),
        takeUntilDestroyed(),
      )
      .subscribe((members) => this.members.set(members));
  }

  load(): void {
    this.error.set('');
    this.reload$.next();
  }

  private fetchMembers(): Observable<ProjectMember[]> {
    this.loading.set(true);
    return this.api.listProjectMembers(this.projectId()).pipe(
      map((res) => res.members),
      catchError((e) => {
        this.error.set(errorMessage(e));
        return EMPTY;
      }),
      finalize(() => this.loading.set(false)),
    );
  }

  add(): void {
    const loginName = this.loginName.value.trim();
    if (this.busy()) return;
    if (!loginName) {
      this.error.set('追加する人のログイン名を入力してください。');
      return;
    }
    this.save(this.api.addProjectMember(this.projectId(), loginName), (member) => {
      const known = this.members()?.some((m) => m.id === member.id) === true;
      this.loginName.reset();
      this.notice.set(
        known
          ? `${member.displayName} は、既に参加者です。`
          : `${member.displayName} を追加しました。`,
      );
    });
  }

  remove(member: ProjectMember): void {
    if (this.busy()) return;
    if (
      !window.confirm(`${member.displayName} を「${this.project().name}」の参加者から外しますか？`)
    )
      return;
    this.save(
      this.api.removeProjectMember(this.projectId(), member.id),
      () => {
        this.notice.set(`${member.displayName} を外しました。`);
        this.focusList();
      },
      { gone: () => this.focusList() },
    );
  }

  leave(member: ProjectMember): void {
    if (this.busy()) return;
    const name = this.project().name;
    // Only an admin still sees the project afterwards; for anyone else the row goes away.
    const stays = this.auth.isAdmin();
    const consequence = stays
      ? ''
      : 'このプロジェクトは開けなくなり、戻るには、もう一度招待してもらう必要があります。';
    if (!window.confirm(`「${name}」から抜けますか？${consequence}`)) return;
    this.save(
      this.session.leave(this.projectId(), member.id),
      () => {
        if (!stays) return this.left.emit();
        this.notice.set(`「${name}」から抜けました。`);
        this.focusList();
      },
      { reload: stays, gone: () => (stays ? this.focusList() : this.left.emit()) },
    );
  }

  /** The button that was pressed goes away with its row, and would take the focus with it. */
  protected focusList(): void {
    this.listElement()?.nativeElement.focus();
  }

  /**
   * Runs one change, then reads the list again: other people may have changed it too. The server deletes
   * the invitations of whoever is added or removed, so those are read again as well.
   * gone runs instead of done when someone else was faster, and the row is about to go away.
   */
  private save<T>(
    change: Observable<T>,
    done: (result: T) => void,
    { reload = true, gone = () => {} }: { reload?: boolean; gone?: () => void } = {},
  ): void {
    this.saving.set(true);
    this.error.set('');
    this.notice.set('');
    change
      .pipe(
        tap((result) => {
          done(result);
          if (!reload) return;
          this.load();
          this.sent()?.load();
        }),
        finalize(() => this.saving.set(false)),
      )
      .subscribe({
        error: (e) => {
          this.error.set(errorMessage(e));
          // Someone else was faster: the member or the whole project is already gone.
          if (e.status === 404) {
            gone();
            this.reload$.next();
            this.sent()?.load();
            this.session.recheck();
          }
        },
      });
  }
}
