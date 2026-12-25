import { computed, signal } from '@angular/core';
import type { AIChatModel, AIProvider } from './api-ai';
import { resolveProvider } from './project-ai-chat-provider';
import { readSavedProvider, saveProvider } from './project-ai-chat-provider-prefs';

/** 「使うAI」の選択。利用者の選択を覚え、選べるものの一覧と突き合わせる */
export class ProjectAiProviderChoice {
  private userId: number | null = null;
  /** 利用者がこのブラウザーで選んだ AI。使えないときも書き換えない */
  private readonly saved = signal<AIProvider | null>(null);
  readonly models = computed(() => this.available() ?? []);
  readonly resolved = computed(() => resolveProvider(this.available(), this.saved()));
  /** 次の質問を送る AI。null なら付けずに送る */
  readonly provider = computed(() => this.resolved().provider);

  /** available は選べるものの一覧。読めていなければ undefined */
  constructor(private readonly available: () => readonly AIChatModel[] | undefined) {}

  /** その利用者の選択を読み直す */
  load(userId: number | null) {
    this.userId = userId;
    this.saved.set(readSavedProvider(userId));
  }

  choose(provider: AIProvider) {
    this.saved.set(provider);
    saveProvider(this.userId, provider);
  }
}
