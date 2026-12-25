import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { Observable, Subject, Subscription, finalize, takeUntil } from 'rxjs';
import { Api } from './api';
import { errorMessage } from './api-error';
import { AuthSession } from './auth-session';
import { ReceivedInvitation } from './models';
import { ProjectSession } from './project-session';
import { Trial } from './trial';

/**
 * ログイン中の人に届いた招待。ヘッダーの下の知らせと、プロジェクト画面が同じものを見る。
 * 利用者が決まるたびに読み直す。お試しの人には届かないので読まない。
 */
@Injectable({ providedIn: 'root' })
export class ProjectInvitations {
  private readonly api = inject(Api);
  private readonly projects = inject(ProjectSession);

  readonly received = signal<ReceivedInvitation[]>([]);
  readonly loadError = signal('');
  /** 参加か断るの要求を送っている間は true */
  readonly answering = signal(false);
  readonly answerError = signal('');
  /** 参加・断った結果。最後の招待が消えた後にも出すので、一覧の外で持つ */
  readonly message = signal('');

  /** 前の利用者の要求は、応答が後から来ても使わない */
  private readonly cleared = new Subject<void>();
  private reading?: Subscription;

  constructor() {
    const auth = inject(AuthSession);
    const trial = inject(Trial);
    // 画面を移るたびに user は新しい物に差し替わるので、ID だけを見る
    const userId = computed(() => auth.user()?.id ?? null);
    effect(() => {
      const id = userId();
      untracked(() => {
        this.clear();
        if (id !== null && !trial.active()) this.refresh();
      });
    });
  }

  private clear(): void {
    this.cleared.next();
    this.received.set([]);
    this.loadError.set('');
    this.answering.set(false);
    this.forgetResult();
  }

  forgetResult(): void {
    this.message.set('');
    this.answerError.set('');
  }

  refresh(): void {
    this.reading?.unsubscribe(); // 参加や断る前に読み始めた一覧で、消した招待を戻さない
    this.reading = this.api
      .listReceivedInvitations()
      .pipe(takeUntil(this.cleared))
      .subscribe({
        next: ({ invitations }) => {
          this.received.set(invitations);
          this.loadError.set('');
        },
        error: (e) => this.loadError.set(errorMessage(e)),
      });
  }

  accept(invitation: ReceivedInvitation, answered: () => void): void {
    this.answer(
      invitation,
      () => this.api.acceptInvitation(invitation.id),
      answered,
      () => {
        this.message.set(`「${invitation.projectName}」に参加しました。`);
        this.projects.load();
      },
    );
  }

  decline(invitation: ReceivedInvitation, answered: () => void): void {
    this.answer(
      invitation,
      () => this.api.declineInvitation(invitation.id),
      answered,
      () => this.message.set(`「${invitation.projectName}」への招待を断りました。`),
    );
  }

  /** answered は、成功しても失敗しても、一覧を直した後に呼ぶ */
  private answer(
    invitation: ReceivedInvitation,
    request: () => Observable<unknown>,
    answered: () => void,
    done: () => void,
  ): void {
    if (this.answering()) return;
    this.answering.set(true);
    this.forgetResult();
    request()
      .pipe(
        takeUntil(this.cleared),
        finalize(() => this.answering.set(false)),
      )
      .subscribe({
        next: () => {
          this.drop(invitation);
          done();
          answered();
        },
        error: (e) => {
          this.answerError.set(errorMessage(e));
          if (e.status === 404) {
            // 期限切れか取り消し。別のタブで参加した後かもしれない
            this.drop(invitation);
            this.projects.recheck();
          }
          answered();
        },
      });
  }

  private drop(invitation: ReceivedInvitation): void {
    this.received.update((list) => list.filter((i) => i.id !== invitation.id));
    this.refresh();
  }
}
