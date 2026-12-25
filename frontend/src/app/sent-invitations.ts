import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed, toObservable } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { EMPTY, Observable, Subject, catchError, finalize, merge, switchMap } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { AuthSession } from './auth-session';
import { Project, ProjectInvitation } from './models';
import { ProjectSession } from './project-session';
import { ignoreRepeatedKey, isRepeatedClick } from './repeated-press';
import { dateTimeInTokyo } from './tokyo-time';

/**
 * The invitations of one project, for those who manage it. Admins add members at once instead, and only
 * see what the creator sent. Nothing here may suggest whether a login name exists: the server does not say.
 */
@Component({
  selector: 'app-sent-invitations',
  imports: [ReactiveFormsModule],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (error()) {
      <p class="form-error" role="alert">{{ error() }}</p>
    }
    @if (!auth.isAdmin()) {
      <form (submit)="$event.preventDefault(); invite()">
        <label [attr.for]="inputId()">招待する人のログイン名</label>
        <div class="row">
          <input
            #loginNameInput
            type="text"
            [id]="inputId()"
            [formControl]="loginName"
            [attr.aria-describedby]="inputId() + '-note'"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
          />
          <button type="submit" class="secondary" [disabled]="busy()">招待</button>
        </div>
        <p class="note" [id]="inputId() + '-note'">
          ログイン名が正しいかは、ここでは分かりません。相手に確かめてください。承認されると参加者になります。
        </p>
      </form>
    }
    <p class="note" role="status">{{ notice() }}</p>
    @if (loadError()) {
      <p class="form-error" role="alert">招待中の一覧を読み込めませんでした。{{ loadError() }}</p>
      <button type="button" class="secondary" (click)="load()">再読み込み</button>
    }
    @if (invitations().length > 0) {
      <h2 #heading tabindex="-1">招待中</h2>
      <ul>
        @for (invitation of invitations(); track invitation.id) {
          <li>
            <span class="name">{{ invitation.loginName }}</span>
            <span class="note">{{ end(invitation) }}（日本時間）まで</span>
            <button
              type="button"
              class="secondary"
              [disabled]="busy()"
              [attr.aria-label]="invitation.loginName + ' への招待を取り消す'"
              (click)="cancel(invitation, $event)"
              (keydown)="ignoreRepeatedKey($event)"
            >
              取り消す
            </button>
          </li>
        }
      </ul>
      <p class="note">
        断られた場合も、期限までは招待中と出ます。
        @if (!auth.isAdmin()) {
          届いていないようなら、ログイン名を確かめ、取り消してから招待し直してください。
        }
      </p>
    }
  `,
  styles: `
    :host,
    form {
      display: grid;
      gap: 0.5rem;
    }
    h2 {
      margin: 0;
      font-size: inherit;
    }
    h2:focus {
      outline: none;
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
export class SentInvitations {
  private readonly api = inject(Api);
  private readonly session = inject(ProjectSession);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  protected readonly auth = inject(AuthSession);
  readonly project = input.required<Project>();
  /** Someone may have joined, or the project is gone: the list of members has to be read again. */
  readonly changed = output<void>();
  /** The button that was pressed went away with the last invitation, and took the focus with it. */
  readonly emptied = output<void>();
  private readonly heading = viewChild<ElementRef<HTMLElement>>('heading');
  private readonly loginNameInput = viewChild<ElementRef<HTMLElement>>('loginNameInput');

  protected readonly invitations = signal<ProjectInvitation[]>([]);
  protected readonly saving = signal(false);
  protected readonly error = signal('');
  protected readonly loadError = signal('');
  protected readonly notice = signal('');
  protected readonly loginName = new FormControl('', { nonNullable: true });
  protected readonly busy = computed(
    () => this.saving() || this.session.mutating() || this.session.switching(),
  );
  protected readonly inputId = computed(() => `project-invite-${this.project().id}`);
  protected readonly ignoreRepeatedKey = ignoreRepeatedKey;
  private readonly projectId = computed(() => this.project().id);
  private readonly reload$ = new Subject<void>();

  constructor() {
    merge(toObservable(this.projectId), this.reload$)
      .pipe(
        switchMap(() =>
          this.api.listProjectInvitations(this.projectId()).pipe(
            catchError((e) => {
              this.loadError.set(errorMessage(e));
              return EMPTY;
            }),
          ),
        ),
        takeUntilDestroyed(),
      )
      .subscribe(({ invitations }) => {
        this.invitations.set(invitations);
        this.loadError.set('');
      });
  }

  load(): void {
    this.reload$.next();
  }

  protected end(invitation: ProjectInvitation): string {
    return dateTimeInTokyo(new Date(invitation.expiresAt));
  }

  protected invite(): void {
    if (this.busy()) return;
    const loginName = this.loginName.value.trim();
    if (!loginName) {
      this.error.set('招待する人のログイン名を入力してください。');
      return;
    }
    this.save(this.api.inviteToProject(this.projectId(), loginName), ({ invitation, created }) => {
      this.loginName.reset();
      this.notice.set(
        created
          ? `${invitation.loginName} を招待しました。`
          : `${invitation.loginName} は招待中です。`,
      );
    });
  }

  protected cancel(invitation: ProjectInvitation, event: MouseEvent): void {
    if (this.busy() || isRepeatedClick(event)) return;
    const button = event.currentTarget;
    const drop = () =>
      this.invitations.update((list) => list.filter((i) => i.id !== invitation.id));
    this.save(
      this.api.cancelProjectInvitation(this.projectId(), invitation.id),
      () => {
        this.notice.set(`${invitation.loginName} への招待を取り消しました。`);
        drop();
      },
      { gone: drop, ended: () => this.moveFocus(button) },
    );
  }

  /**
   * gone runs when what was to be changed, or the whole project, is not there any more; ended runs after
   * every answer.
   */
  private save<T>(
    request: Observable<T>,
    done: (result: T) => void,
    { gone = () => {}, ended = () => {} }: { gone?: () => void; ended?: () => void } = {},
  ): void {
    this.saving.set(true);
    this.error.set('');
    this.notice.set('');
    request.pipe(finalize(() => this.saving.set(false))).subscribe({
      next: (result) => {
        done(result);
        this.load();
        ended();
      },
      error: (e) => {
        this.error.set(errorMessage(e));
        if (e.status === 404) {
          gone();
          this.session.recheck();
        }
        // Probably the invited person was faster. 409 is also the limit, where reading again does no harm.
        if (e.status === 404 || e.status === 409) {
          this.load();
          this.changed.emit();
        }
        ended();
      },
    });
  }

  /** Away from the pressed button, which is gone or was disabled. Not if the user went on elsewhere. */
  private moveFocus(pressed: EventTarget | null): void {
    if (this.destroyRef.destroyed) return; // closed while the answer was on its way
    const focused = document.activeElement;
    if (focused && focused !== document.body && focused !== pressed) return;
    afterNextRender(
      () => {
        const next = this.heading() ?? this.loginNameInput();
        if (next) next.nativeElement.focus();
        else this.emptied.emit();
      },
      { injector: this.injector },
    );
  }
}
