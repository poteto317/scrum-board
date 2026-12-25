import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  Injector,
  afterNextRender,
  inject,
  output,
  viewChild,
} from '@angular/core';
import { ReceivedInvitation } from './models';
import { ProjectInvitations } from './project-invitations';
import { ignoreRepeatedKey, isRepeatedClick } from './repeated-press';
import { dateTimeInTokyo } from './tokyo-time';

/** 自分に届いた招待に、参加するか断るかを答える */
@Component({
  selector: 'app-received-invitations',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p role="status">{{ invitations.message() }}</p>
    @if (invitations.answerError()) {
      <p class="form-error" role="alert">{{ invitations.answerError() }}</p>
    }
    @if (invitations.loadError()) {
      <p class="form-error" role="alert">
        届いた招待を読み込めませんでした。{{ invitations.loadError() }}
      </p>
      <button type="button" class="secondary" (click)="invitations.refresh()">再読み込み</button>
    }
    @if (invitations.received().length > 0) {
      <h2 #heading tabindex="-1">届いた招待</h2>
      <ul>
        @for (invitation of invitations.received(); track invitation.id) {
          <li>
            <div>
              <strong>{{ invitation.projectName }}</strong>
              <p>
                招待した人: {{ invitation.invitedBy.displayName }}（{{
                  invitation.invitedBy.loginName
                }}）
              </p>
              <p>期限: {{ end(invitation) }}（日本時間）</p>
            </div>
            <button
              type="button"
              class="primary"
              [disabled]="invitations.answering()"
              [attr.aria-label]="'「' + invitation.projectName + '」に参加する'"
              (click)="accept(invitation, $event)"
              (keydown)="ignoreRepeatedKey($event)"
            >
              参加する
            </button>
            <button
              type="button"
              class="secondary"
              [disabled]="invitations.answering()"
              [attr.aria-label]="'「' + invitation.projectName + '」への招待を断る'"
              (click)="decline(invitation, $event)"
              (keydown)="ignoreRepeatedKey($event)"
            >
              断る
            </button>
          </li>
        }
      </ul>
      <p>心当たりのない招待は「断る」を押してください。</p>
    }
  `,
  styles: `
    h2 {
      margin: 0 0 0.5rem;
      font-size: 1rem;
    }
    h2:focus {
      outline: none;
    }
    ul {
      list-style: none;
      margin: 0;
      padding: 0;
    }
    li {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 0.5rem;
      padding: 0.75rem 0;
      border-bottom: 1px solid var(--line);
    }
    li > div {
      flex: 1 1 14rem;
      min-width: 0;
      overflow-wrap: anywhere;
    }
    li p,
    ul + p {
      margin: 0.25rem 0 0;
      color: var(--muted);
      font-size: 0.85rem;
    }
    ul + p {
      margin: 0.5rem 0 1.5rem;
    }
  `,
})
export class ReceivedInvitations {
  protected readonly invitations = inject(ProjectInvitations);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private readonly host: HTMLElement = inject(ElementRef).nativeElement;
  private readonly heading = viewChild<ElementRef<HTMLElement>>('heading');
  /** 押したボタンが最後の招待と一緒に消えた。フォーカスは親が移す */
  readonly emptied = output<void>();
  protected readonly ignoreRepeatedKey = ignoreRepeatedKey;

  constructor() {
    this.invitations.forgetResult();
    this.invitations.refresh();
  }

  protected end(invitation: ReceivedInvitation): string {
    return dateTimeInTokyo(new Date(invitation.expiresAt));
  }

  protected accept(invitation: ReceivedInvitation, event: MouseEvent): void {
    if (isRepeatedClick(event)) return;
    this.invitations.accept(invitation, this.moveFocus);
  }

  protected decline(invitation: ReceivedInvitation, event: MouseEvent): void {
    if (isRepeatedClick(event)) return;
    const ok = window.confirm(
      `「${invitation.projectName}」への招待を断りますか？断ったことは、招待した人には伝わりません。後で参加したくなったら、招待を取り消して、もう一度招待してもらってください。`,
    );
    if (ok) this.invitations.decline(invitation, this.moveFocus);
  }

  /** 次の招待のボタンには移さない。待つ間にほかへ移っていれば、そのままにする */
  private readonly moveFocus = () => {
    if (this.destroyRef.destroyed) return; // 応答を待つ間に、ほかの画面へ移った
    const focused = document.activeElement;
    if (focused && focused !== document.body && !this.host.contains(focused)) return;
    afterNextRender(
      () => {
        const heading = this.heading();
        if (heading) heading.nativeElement.focus();
        else this.emptied.emit();
      },
      { injector: this.injector },
    );
  };
}
