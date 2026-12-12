// 列の役割を決める列名（完全一致）。backend の column_role.go と揃える。
const DONE_COLUMN_NAME = 'Done';
const CLOSE_COLUMN_NAME = 'Close';

export function isDoneColumnName(name: string): boolean {
  return name === DONE_COLUMN_NAME;
}

export function isCloseColumnName(name: string): boolean {
  return name === CLOSE_COLUMN_NAME;
}
