#!/usr/bin/env node
/** Guard: styles.css shared chrome + dialog flex; app.css header project switcher center (#225); list-filter-bar.css label margin reset (#253); styles.css .layout-toggle label margin/nowrap/input width (#254); styles.css .primary background and the shared button nowrap (#256); recurring.css .checkbox-row checkbox flex/width/margin, no-wrap and top margin (#257); recurring.css .recurring-main flex + wrap so the cron label wraps on narrow screens (#260); recurring.css .recurring-date-hint list margin/indent/wrap (#261); settings.css .reopen-mode options layout (#262); settings.css .unlimited-label white-space and .unlimited-label input width/margin (#263); item-templates.css list layout (#264); project-ai-chat.css .ai-chat-cross-project nowrap (#290); project-ai-chat.css .ai-chat-options column layout and checkbox margin/width resets (#371); app.css header lists above the AI chat dock (#372); styles.css breadcrumb, page heading and sr-only rules that the pages rely on (#385), and the page heading that wraps its buttons below the title (#431); styles.css .task-card-body touch-action (#455). */
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { marginIsResetByRule, ruleDeclares, stripCssComments, withoutAtRuleBlocks } from './css-contract.mjs';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
// Comments are stripped so a commented-out declaration cannot satisfy a contract.
const readCss = (path) => stripCssComments(readFileSync(resolve(root, path), 'utf8'));
const styles = readCss('src/styles.css');
const appCss = readCss('src/app/app.css');
// Contracts must hold at every width, so rules that only exist inside a media query do not count.
const recurringCss = withoutAtRuleBlocks(readCss('src/app/recurring.css'));
const settingsCss = withoutAtRuleBlocks(readCss('src/app/settings.css'));
const itemTemplatesCss = withoutAtRuleBlocks(readCss('src/app/item-templates.css'));
const projectAiChatCss = withoutAtRuleBlocks(readCss('src/app/project-ai-chat.css'));

const styleChecks = [
  [
    'dialog.modal-backdrop[open] flex',
    /dialog\.modal-backdrop\[open\]\s*\{[^}]*display:\s*flex[^}]*align-items:\s*center[^}]*justify-content:\s*center[^}]*padding:\s*24px/s,
  ],
  ['.eyebrow accent chrome', /\.eyebrow\s*\{[^}]*color:\s*var\(--accent\)[^}]*letter-spacing:\s*2\.3px/s],
  [
    'board-page card-quick-actions',
    /\.board-page\s+\.task-card\s+\.card-quick-actions\s*\{[^}]*display:\s*flex/s,
  ],
  [
    'board-page copy-card-link static',
    /\.board-page\s+\.task-card\s+\.card-quick-actions\s+\.copy-card-link\s*\{[^}]*position:\s*static/s,
  ],
  [
    'task-card-body shows no iOS link preview over a long-press drag (#457)',
    /\.task-card:not\(\.cdk-drag-disabled\) \.task-card-body\s*\{[^}]*-webkit-touch-callout:\s*none/s,
  ],
  [
    // CDK puts an inline touch-action: none on a drag handle; without !important a finger cannot scroll from a card.
    'task-card-body keeps touch scrolling (#455)',
    /\.task-card-body\s*\{[^}]*touch-action:\s*auto\s*!important/s,
  ],
  [
    'page-topbar breadcrumb ellipsis (#167)',
    /\.page-topbar\s*>\s*\.breadcrumb\s*\{[^}]*min-width:\s*0[^}]*text-overflow:\s*ellipsis/s,
  ],
];

const listFilterCss = readCss('src/app/list-filter-bar.css');

const appChecks = [
  [
    'app-header grid center (#225)',
    /\.app-header\s*\{[^}]*display:\s*grid[^}]*grid-template-columns:\s*1fr\s+auto\s+1fr/s,
  ],
  [
    'app-header switcher column 2 (#225)',
    /\.app-header\s*>\s*app-project-switcher\s*\{[^}]*grid-column:\s*2[^}]*justify-self:\s*center/s,
  ],
  [
    'app-header trailing column 3 (#225)',
    /\.app-header\s*>\s*\.header-trailing\s*\{[^}]*grid-column:\s*3[^}]*justify-self:\s*end/s,
  ],
];

let failed = false;
for (const [name, re] of styleChecks) {
  if (!re.test(styles)) {
    console.error(`styles.css missing contract: ${name}`);
    failed = true;
  }
}
for (const [name, re] of appChecks) {
  if (!re.test(appCss)) {
    console.error(`app.css missing contract: ${name}`);
    failed = true;
  }
}
// The global `label { margin: 23px 0 10px }` must stay cancelled: all four sides end at 0 (#253).
if (!marginIsResetByRule(listFilterCss, '.list-filter-query')) {
  console.error('list-filter-bar.css missing contract: list-filter-query cancels global label margin (#253)');
  failed = true;
}
// Keep status pill buttons shrink-safe and let long status names wrap inside the fieldset (#349, #434).
for (const [selector, prop, value] of [
  ['.list-filter-status', 'flex-shrink', '0'],
  ['.list-filter-status', 'max-width', '100%'],
  ['.list-filter-status-name', 'overflow-wrap', 'anywhere'],
]) {
  if (!ruleDeclares(listFilterCss, selector, prop, value)) {
    console.error(`list-filter-bar.css missing contract: ${selector} { ${prop}: ${value} } (#349, #434)`);
    failed = true;
  }
}
// The global label margin must also stay cancelled on the board toolbar's free-layout toggle (#254).
if (!marginIsResetByRule(styles, '.layout-toggle')) {
  console.error('styles.css missing contract: .layout-toggle label margin reset (#254)');
  failed = true;
}
for (const [selector, prop, value, card] of [
  ['.layout-toggle', 'white-space', 'nowrap', '#254'],
  ['.layout-toggle input', 'flex', 'none', '#254'],
  ['.layout-toggle input', 'width', 'auto', '#254'],
  // Button background/border/padding come from these classes (bare `button` rules only cover font, disabled and focus); the recurring page add/save buttons rely on them (#256).
  ['.primary', 'background', 'var(--accent)', '#256'],
  ['.primary, .secondary, .danger-button', 'white-space', 'nowrap', '#256'],
]) {
  if (!ruleDeclares(styles, selector, prop, value)) {
    console.error(`styles.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// Pin the "有効" checkbox row: the global `input { width: 100% }` and the default checkbox margin stay cancelled, the label does not wrap, and its top margin stays (#257).
for (const [selector, prop, value, card] of [
  ['.checkbox-row input', 'flex', 'none', '#257'],
  ['.checkbox-row input', 'width', 'auto', '#257'],
  ['.checkbox-row input', 'margin', '0', '#257'],
  ['.checkbox-row', 'white-space', 'nowrap', '#257'],
  ['.checkbox-row', 'margin-top', '0.35rem', '#257'],
]) {
  if (!ruleDeclares(recurringCss, selector, prop, value)) {
    console.error(`recurring.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// Pin the rule row's flex + wrap so a long cron label wraps instead of overflowing on narrow screens (#260).
for (const [selector, prop, value, card] of [
  ['.recurring-main', 'display', 'flex', '#260'],
  ['.recurring-main', 'flex-wrap', 'wrap', '#260'],
]) {
  if (!ruleDeclares(recurringCss, selector, prop, value)) {
    console.error(`recurring.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// Pin the date-placeholder list's spacing, indent and wrapping so the list neither collapses nor overflows on narrow screens (#261).
for (const [selector, prop, value, card] of [
  ['.recurring-date-hint ul', 'margin', '0.25rem 0 0', '#261'],
  ['.recurring-date-hint ul', 'padding-inline-start', '1.25rem', '#261'],
  ['.recurring-date-hint li', 'overflow-wrap', 'anywhere', '#261'],
]) {
  if (!ruleDeclares(recurringCss, selector, prop, value)) {
    console.error(`recurring.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// The global `label { margin: 23px 0 10px }` and the radio's default margin must stay cancelled on the "再表示時の初期画面" options: all four sides end at 0 (#262).
for (const selector of ['.reopen-mode label', '.reopen-mode input']) {
  if (!marginIsResetByRule(settingsCss, selector)) {
    console.error(`settings.css missing contract: ${selector} cancels the margin (#262)`);
    failed = true;
  }
}
// Pin the "再表示時の初期画面" options' layout: one row, radio centred on the text, long text cut with an ellipsis instead of widening the row (#262).
for (const [selector, prop, value, card] of [
  ['.reopen-mode label', 'display', 'flex', '#262'],
  ['.reopen-mode label', 'align-items', 'center', '#262'],
  ['.reopen-mode label', 'white-space', 'nowrap', '#262'],
  ['.reopen-mode', 'padding', '0', '#262'],
  ['.reopen-mode', 'min-width', '0', '#262'],
  ['.reopen-mode input', 'flex', 'none', '#262'],
  ['.reopen-mode input', 'width', 'auto', '#262'],
  ['.reopen-mode-text', 'min-width', '0', '#262'],
  ['.reopen-mode-text', 'overflow', 'hidden', '#262'],
  ['.reopen-mode-text', 'text-overflow', 'ellipsis', '#262'],
]) {
  if (!ruleDeclares(settingsCss, selector, prop, value)) {
    console.error(`settings.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// The checkbox's default margin must stay cancelled on the "上限なし" row: all four sides end at 0 (#263).
if (!marginIsResetByRule(settingsCss, '.unlimited-label input')) {
  console.error('settings.css missing contract: .unlimited-label input cancels the margin (#263)');
  failed = true;
}
// Pin the "上限なし" row: no wrap, and the checkbox keeps its natural width (#263).
for (const [selector, prop, value, card] of [
  ['.unlimited-label', 'white-space', 'nowrap', '#263'],
  ['.unlimited-label input', 'width', 'auto', '#263'],
]) {
  if (!ruleDeclares(settingsCss, selector, prop, value)) {
    console.error(`settings.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// Pin the item-templates page's list layout (#264): the add button keeps its content width, the name is cut with an ellipsis
// instead of widening the row, and the row's buttons share one height and minimum width.
for (const [selector, prop, value] of [
  ['.item-template-manage-list', 'grid-template-columns', 'minmax(0, 1fr)'],
  ['.item-template-add', 'justify-self', 'start'],
  ['.item-template-name', 'flex', '1 1 8rem'],
  ['.item-template-name', 'overflow', 'hidden'],
  ['.item-template-name', 'text-overflow', 'ellipsis'],
  ['.item-template-name', 'white-space', 'nowrap'],
  ['.item-template-name', 'text-align', 'left'],
  ['.item-template-actions', 'display', 'flex'],
  ['.item-template-actions', 'flex-wrap', 'wrap'],
  ['.item-template-actions button', 'height', '2.25rem'],
  ['.item-template-actions button', 'min-width', '2.25rem'],
  ['.item-template-actions button', 'padding', '0 0.75rem'],
  ['.drag-handle', 'height', '2.25rem'],
  ['.drag-handle', 'min-width', '2.25rem'],
]) {
  if (!ruleDeclares(itemTemplatesCss, selector, prop, value)) {
    console.error(`item-templates.css missing contract: ${selector} { ${prop}: ${value} } (#264)`);
    failed = true;
  }
}
// Colours and borders (#264): a disabled secondary button in the list stays readable and distinct from an enabled one, and the drag handle has no
// border or background. Kept apart from the layout contract above: they change for different reasons.
for (const [selector, prop, value] of [
  ['.drag-handle', 'border', '0'],
  ['.drag-handle', 'background', 'transparent'],
  ['.item-template-actions .secondary:disabled', 'opacity', '1'],
  ['.item-template-actions .secondary:disabled', 'border-color', 'transparent'],
  ['.item-template-actions .secondary:disabled', 'background', '#f1f3ec'],
  ['.item-template-actions .secondary:disabled', 'color', '#7d8774'],
]) {
  if (!ruleDeclares(itemTemplatesCss, selector, prop, value)) {
    console.error(`item-templates.css missing contract: ${selector} { ${prop}: ${value} } (#264)`);
    failed = true;
  }
}
const switcherBlock = appCss.match(/\.app-header\s*>\s*app-project-switcher\s*\{([^}]*)\}/);
if (!switcherBlock) {
  console.error('app.css missing contract: .app-header > app-project-switcher block');
  failed = true;
} else if (/margin-left:\s*auto/.test(switcherBlock[1])) {
  console.error('app.css regression: .app-header > app-project-switcher still has margin-left: auto');
  failed = true;
}
if (/\.page-topbar\s*>\s*app-project-switcher\s*\{/.test(styles)) {
  console.error('styles.css regression: page-topbar > app-project-switcher should be removed (#225)');
  failed = true;
}
// Pin the AI chat "プロジェクト横断で検索" label to one line; narrow screens wrap the whole flex row (#290).
for (const [selector, prop, value, card] of [
  ['.ai-chat-cross-project', 'white-space', 'nowrap', '#290'],
  // The two compose checkboxes stack, without the global label margin and input width.
  ['.ai-chat-options', 'display', 'flex', '#371'],
  ['.ai-chat-options', 'flex-direction', 'column', '#371'],
  ['.ai-chat-cross-project', 'margin', '0', '#371'],
  ['.ai-chat-cross-project input', 'width', 'auto', '#371'],
]) {
  if (!ruleDeclares(projectAiChatCss, selector, prop, value)) {
    console.error(`project-ai-chat.css missing contract: ${selector} { ${prop}: ${value} } (${card})`);
    failed = true;
  }
}
// The header lists must open above the AI chat dock: the header stacking context is lifted while one is open (#372).
for (const [css, file, selector, value] of [
  [withoutAtRuleBlocks(appCss), 'app.css', '.app-header:has(.header-menu-popover, .project-dropdown)', '14'],
  [withoutAtRuleBlocks(readCss('src/app/ai-chat-fab.css')), 'ai-chat-fab.css', '.ai-chat-fab-root', '13'],
]) {
  if (!ruleDeclares(css, selector, 'z-index', value)) {
    console.error(`${file} missing contract: ${selector} { z-index: ${value} } (#372)`);
    failed = true;
  }
}
// Keep copy feedback below the header project switcher at every breakpoint (#345).
const bannerCss = withoutAtRuleBlocks(readCss('src/app/copy-feedback-banner.css'));
for (const [prop, value] of [
  ['position', 'fixed'],
  ['top', 'auto'],
  ['bottom', 'calc(16px + env(safe-area-inset-bottom, 0px))'],
  ['pointer-events', 'none'],
]) {
  if (!ruleDeclares(bannerCss, '.copy-feedback-banner', prop, value)) {
    console.error(`copy-feedback-banner.css missing contract: ${prop}: ${value} (#345)`);
    failed = true;
  }
}
// The pages dropped their own copies of these rules (#385), so these styles.css declarations are now their only source.
// The wrap and the title's minimum width keep the buttons from squeezing the title on narrow screens (#431).
const unconditionalStyles = withoutAtRuleBlocks(styles);
for (const [selector, declarations] of [
  ['.breadcrumb', { color: 'var(--muted)', 'font-size': '12px', display: 'flex', gap: '12px' }],
  ['.breadcrumb a', { 'text-decoration': 'none', color: 'var(--muted)' }],
  ['.breadcrumb a:hover', { color: 'var(--ink)' }],
  ['.breadcrumb strong', { 'font-weight': '500', color: 'var(--ink)' }],
  ['.breadcrumb span', { color: '#c3c7c2' }],
  [
    '.page-heading',
    {
      display: 'flex',
      'align-items': 'flex-start',
      gap: '20px',
      margin: '37px 0 28px',
      'flex-wrap': 'wrap',
    },
  ],
  [
    '.page-heading > :first-child',
    { flex: '1 1 0', 'min-width': 'min(100%, 240px)', 'overflow-wrap': 'anywhere' },
  ],
  [
    '.eyebrow',
    {
      color: 'var(--accent)',
      'font-size': '10px',
      'font-weight': '750',
      'letter-spacing': '2.3px',
      'margin-bottom': '12px',
    },
  ],
  [
    'h1',
    {
      'font-size': '36px',
      'letter-spacing': '-1px',
      'line-height': '1.4',
      'font-weight': '650',
      margin: '0',
    },
  ],
  ['.page-heading p', { 'font-size': '14px', color: 'var(--muted)', margin: '12px 0 0' }],
  [
    '.sr-only',
    {
      position: 'absolute',
      width: '1px',
      height: '1px',
      padding: '0',
      margin: '-1px',
      overflow: 'hidden',
      clip: 'rect(0, 0, 0, 0)',
      'white-space': 'nowrap',
      border: '0',
    },
  ],
]) {
  for (const [prop, value] of Object.entries(declarations)) {
    if (!ruleDeclares(unconditionalStyles, selector, prop, value)) {
      console.error(`styles.css missing contract: ${selector} { ${prop}: ${value} } (#385, #431)`);
      failed = true;
    }
  }
}
if (failed) process.exit(1);
console.log('ok: styles.css shared chrome + dialog flex; app.css header switcher contracts; list-filter-bar.css label margin reset');
