import { DestroyRef, Injector, NgZone } from '@angular/core';
import { Api } from './api';
import { scopedProjectId } from './api-query';
import { AppOrigin } from './app-origin';
import { CommandMenu } from './command-menu';
import { CopyCommandFeedback } from './copy-command-feedback';
import { CopyLinkFeedback } from './copy-link-feedback';
import { LatestCopyFeedback } from './latest-copy-feedback';

/** A list of items' copy actions: the link and the command menu, which share one status banner. */
export function createItemCopyActions(deps: {
  api: Api;
  appOrigin: AppOrigin;
  destroyRef: DestroyRef;
  zone: NgZone;
  injector: Injector;
}) {
  const { api, appOrigin, destroyRef, zone, injector } = deps;
  const copyStatus = new LatestCopyFeedback(destroyRef);
  const linkCopy = new CopyLinkFeedback(destroyRef, copyStatus);
  const commandCopy = new CopyCommandFeedback(destroyRef, copyStatus);
  return {
    copyLinkAnnouncement: linkCopy.message,
    copyCommandAnnouncement: commandCopy.message,
    copyFeedback: copyStatus.message,
    copyFeedbackKind: copyStatus.kind,
    commandMenu: new CommandMenu({ api, appOrigin, commandCopy, zone, injector }),
    async copyItemLink(number: number, projectId?: number): Promise<void> {
      const origin = await appOrigin.resolve();
      return linkCopy.copyItemNumber(number, origin, scopedProjectId(projectId));
    },
  };
}
