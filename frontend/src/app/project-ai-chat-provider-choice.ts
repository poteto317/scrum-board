import { computed, signal } from '@angular/core';
import type { AIChatModel } from './api-ai';
import { resolveProvider } from './project-ai-chat-provider';
import { readSavedChoice, saveProvider } from './project-ai-chat-provider-prefs';

function resolveChoice(models: readonly AIChatModel[] | undefined, saved: AIChatModel | null) {
  const result = resolveProvider(models, saved?.provider ?? null);
  if (!models && saved?.model) return { ...result, selected: saved };
  const selected =
    models?.find((m) => m.provider === saved?.provider && m.model === saved?.model) ??
    models?.find((m) => m.provider === result.provider);
  return { ...result, selected };
}

/** 「AIモデル」の選択。利用者の選択を覚え、選べるものの一覧と突き合わせる */
export class ProjectAiProviderChoice {
  private userId: number | null = null;
  /** 利用者がこのブラウザーで選んだ AI。使えないときも書き換えない */
  private readonly saved = signal<AIChatModel | null>(null);
  readonly models = computed(() => this.available() ?? []);
  readonly resolved = computed(() => resolveChoice(this.available(), this.saved()));
  /** 次の質問を送る AI。null なら付けずに送る */
  readonly provider = computed(() => this.resolved().provider);

  readonly selected = computed(() => this.resolved().selected);

  /** available は選べるものの一覧。読めていなければ undefined */
  constructor(private readonly available: () => readonly AIChatModel[] | undefined) {}

  /** その利用者の選択を読み直す */
  load(userId: number | null) {
    this.userId = userId;
    this.saved.set(readSavedChoice(userId));
  }

  choose(choice: AIChatModel) {
    if (!choice) return;
    this.saved.set(choice);
    saveProvider(this.userId, choice.provider, choice.model);
  }
}
