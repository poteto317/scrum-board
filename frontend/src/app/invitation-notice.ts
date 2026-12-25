import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { HEADER_BAND_STYLES, addBandToHeaderHeight } from './header-band';
import { ProjectInvitations } from './project-invitations';

/** ヘッダーの下に、招待が届いていることを出す。届いているときだけ置く */
@Component({
  selector: 'app-invitation-notice',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span>プロジェクトへの招待が {{ invitations.received().length }} 件あります。</span>
    <a routerLink="/projects">確認する</a>
  `,
  host: { role: 'region', 'aria-label': 'プロジェクトへの招待' },
  styles: HEADER_BAND_STYLES,
})
export class InvitationNotice {
  protected readonly invitations = inject(ProjectInvitations);

  constructor() {
    addBandToHeaderHeight();
  }
}
