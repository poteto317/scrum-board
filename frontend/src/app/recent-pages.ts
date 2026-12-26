import { computed, effect, inject, Injectable, linkedSignal } from '@angular/core';
import { AuthSession } from './auth-session';
import { parseProjectQueryParam } from './project-query';
import { projectIdUrlValue } from './project-url-names';

interface RecentPage {
  path: string;
  label: string;
  projectId: number;
}

const labels = new Map([
  ['/', 'ボード'],
  ['/backlog', 'バックログ'],
  ['/roadmap', 'ロードマップ'],
  ['/sprints', 'スプリント'],
  ['/trash', 'ゴミ箱'],
  ['/archive', 'アーカイブ'],
  ['/users', 'ユーザー管理'],
  ['/projects', 'プロジェクト管理'],
  ['/recurring', '繰り返し'],
  ['/coverage', 'カバレッジ'],
  ['/perf', '計測'],
  ['/code-lines', 'コード行数'],
  ['/settings', '設定'],
  ['/item-templates', 'チケットテンプレート'],
  ['/weekly-report', '週報'],
  ['/ai-chat', 'AIに聞く'],
]);

function pageLabel(path: string): string | undefined {
  const item = /^\/items\/([1-9]\d*)(\/solution)?$/.exec(path);
  if (item && Number.isSafeInteger(Number(item[1]))) {
    return 'チケット #' + item[1] + (item[2] ? ' ソリューション' : '');
  }
  const sprint = /^\/sprints\/([1-9]\d*)$/.exec(path);
  if (sprint && Number.isSafeInteger(Number(sprint[1]))) return 'スプリント #' + sprint[1];
  const tech = /^\/projects\/([1-9]\d*)\/tech$/.exec(path);
  if (tech && Number.isSafeInteger(Number(tech[1])))
    return 'プロジェクト #' + tech[1] + ' の技術情報';
  return labels.get(path);
}

function readEnabled(key: string | null): boolean {
  if (!key) return false;
  try {
    return localStorage.getItem(key) !== '0';
  } catch {
    return true;
  }
}

@Injectable({ providedIn: 'root' })
export class RecentPages {
  private readonly auth = inject(AuthSession);
  // A refreshed /me object for the same account must not reset the list.
  private readonly key = computed(() => {
    const id = this.auth.user()?.id;
    return id ? 'scrumboard:recent-pages:' + id : null;
  });
  private readonly visible = linkedSignal(() => readEnabled(this.key()));
  readonly enabled = this.visible.asReadonly();
  private readonly history = linkedSignal({
    source: this.key,
    computation: () => new Map<number, readonly RecentPage[]>(),
  });

  constructor() {
    // Even when logout removes the sidebar, observe the null key before the same user returns.
    effect(() => {
      this.key();
    });
  }

  setEnabled(value: boolean): void {
    const key = this.key();
    if (!key) return;
    this.visible.set(value);
    try {
      localStorage.setItem(key, value ? '1' : '0');
    } catch {
      // The tab can still use the selected preference.
    }
  }

  record(url: string, projectId: number): void {
    if (!this.key() || !Number.isSafeInteger(projectId) || projectId <= 0) return;
    const [path, query] = url.split('#', 1)[0].split('?', 2);
    const label = pageLabel(path);
    if (!label) return;
    const values = new URLSearchParams(query).getAll('project').map((v) => projectIdUrlValue(v));
    const project = parseProjectQueryParam(values);
    if (project.kind === 'invalid' || (project.kind === 'ok' && project.id !== projectId)) return;

    this.history.update((history) => {
      const previous = history.get(projectId) ?? [];
      if (previous[0]?.path === path) return history;
      const next = [{ path, label, projectId }, ...previous.filter((page) => page.path !== path)];
      return new Map(history).set(projectId, next.slice(0, 5));
    });
  }

  forProject(projectId: number | null): readonly RecentPage[] {
    return projectId == null ? [] : (this.history().get(projectId) ?? []);
  }
}
