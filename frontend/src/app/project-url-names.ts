import { signal } from '@angular/core';

export interface UrlProject {
  id: number;
  name: string;
}

/** URL の project= に名前を使うためのプロジェクト一覧。project-url-sync が ProjectSession から写し、名前入り URL を直接開いたときは resolveProjectUrl も書く */
export const urlProjects = signal<readonly UrlProject[]>([]);

/** 数字だけの名前は ID と区別できず、同名は 1 件に決まらないので使わない */
function usableName(name: string, list: readonly UrlProject[]): boolean {
  return name.trim() !== '' && !/^\d+$/.test(name.trim()) && list.filter((p) => p.name === name).length === 1;
}

/** ID を URL の値にする（エンコード前）。名前が使えないときは ID のまま */
export function projectUrlValue(id: number, list: readonly UrlProject[] = urlProjects()): string {
  const project = list.find((p) => p.id === id);
  return project && usableName(project.name, list) ? project.name : String(id);
}

/** URL の値を ID の文字列にする。引けない値はそのまま返し、読み手が「見つからない」にする */
export function projectIdUrlValue(value: string, list: readonly UrlProject[] = urlProjects()): string {
  if (!usableName(value, list)) return value;
  const project = list.find((p) => p.name === value);
  return project ? String(project.id) : value;
}
