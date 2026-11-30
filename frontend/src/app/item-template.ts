export type ItemTemplate = {
  id: number;
  projectId: number;
  name: string;
  titleTemplate: string;
  descriptionTemplate: string;
  position: number;
};

export const ITEM_TEMPLATE_NONE_LABEL = '（テンプレートなし）';
export const ITEM_TEMPLATE_LIST_LOAD_FAILURE = 'テンプレート一覧を読み込めませんでした';
export const ITEM_TEMPLATE_CREATE_SUCCESS = 'テンプレートを追加しました';
export const ITEM_TEMPLATE_UPDATE_SUCCESS = 'テンプレートを更新しました';
export const ITEM_TEMPLATE_DELETE_SUCCESS = 'テンプレートを削除しました';
export const ITEM_TEMPLATE_DELETE_CONFIRM = 'このテンプレートを削除しますか？';
export const ITEM_TEMPLATE_MANAGE_LABEL = 'テンプレート管理';

/** 字面 `{{url}}` のみ置換（resolveCommand と同契約）。未知・大文字・空白入り・未閉じは残す。 */
export function resolveItemTemplatePlaceholders(
  text: string,
  vars: { url?: string | null } = {},
): string {
  const url = vars.url ?? '';
  return text.split('{{url}}').join(url);
}

/** null = 「テンプレートなし」→ 空文字。適用時は常に `{ url: '' }` で置換。 */
export function applyItemTemplate(
  t: Pick<ItemTemplate, 'titleTemplate' | 'descriptionTemplate'> | null,
): { title: string; description: string } {
  if (!t) return { title: '', description: '' };
  const vars = { url: '' };
  return {
    title: resolveItemTemplatePlaceholders(t.titleTemplate, vars),
    description: resolveItemTemplatePlaceholders(t.descriptionTemplate, vars),
  };
}
