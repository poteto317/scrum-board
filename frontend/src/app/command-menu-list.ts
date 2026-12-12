import { NgStyle } from '@angular/common';
import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { COMMAND_ITEM_MENU_EMPTY, CommandTemplate } from './command-template';

/** The list of a "copy command" menu: the error, loading, empty or command rows. */
@Component({
  selector: 'app-command-menu-list',
  imports: [NgStyle],
  changeDetection: ChangeDetectionStrategy.Eager,
  templateUrl: './command-menu-list.html',
  styleUrl: './command-menu-list.css',
})
export class CommandMenuList {
  readonly templates = input.required<CommandTemplate[]>();
  readonly loading = input(false);
  readonly error = input('');
  readonly menuStyle = input<Record<string, string>>({});
  /** Fixed coordinates, so a scrolling list cannot clip the menu. */
  readonly fixed = input(false);
  readonly picked = output<{ template: string; event: Event }>();

  readonly emptyLabel = COMMAND_ITEM_MENU_EMPTY;
}
