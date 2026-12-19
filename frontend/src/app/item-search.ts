import { HttpClient } from '@angular/common/http';
import {
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  OnDestroy,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { Subscription, switchMap, timer } from 'rxjs';
import { AuthSession } from './auth-session';
import { ProjectSession } from './project-session';

interface SearchResult {
  items: { projectId: number; number: number; title: string; archived: boolean }[];
  hasMore: boolean;
}

@Component({
  selector: 'app-item-search',
  imports: [RouterLink],
  templateUrl: './item-search.html',
  styleUrl: './item-search.css',
})
export class ItemSearch implements OnDestroy {
  private readonly http = inject(HttpClient);
  private readonly auth = inject(AuthSession);
  private readonly session = inject(ProjectSession);
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');
  private readonly input = viewChild.required<ElementRef<HTMLInputElement>>('query');
  private readonly trigger = viewChild.required<ElementRef<HTMLButtonElement>>('trigger');
  protected readonly project = computed(() =>
    this.session.projects().find((p) => p.id === this.session.activeId()),
  );
  protected readonly context = computed(() => {
    const user = this.auth.user();
    const project = this.project();
    if (
      !user ||
      user.disabled ||
      this.auth.status() !== 'authenticated' ||
      this.session.switching() ||
      !project
    )
      return null;
    return `${user.id}:${user.role}:${project.id}`;
  });
  protected readonly message = signal('');
  protected readonly result = signal<SearchResult | null>(null);
  private openedFor: string | null = null;
  private pending?: Subscription;
  private composing = false;

  constructor() {
    inject(Router)
      .events.pipe(takeUntilDestroyed())
      .subscribe((event) => {
        if (event instanceof NavigationEnd && this.openedFor) this.close();
      });
    effect(() => {
      if (this.context() !== this.openedFor) this.close();
    });
  }

  protected open() {
    this.openedFor = this.context();
    if (!this.openedFor) return;
    this.dialog().nativeElement.showModal();
    this.input().nativeElement.focus();
  }

  protected close() {
    const dialog = this.dialog().nativeElement;
    if (!dialog.open) return;
    this.openedFor = null;
    this.composing = false;
    this.input().nativeElement.value = '';
    this.reset();
    dialog.close();
    this.trigger().nativeElement.focus();
  }

  private reset() {
    this.pending?.unsubscribe();
    this.result.set(null);
    this.message.set('');
  }

  protected search(value: string, composing = this.composing) {
    this.reset();
    this.composing = composing;
    const query = value.trim();
    const projectId = this.project()?.id;
    if (composing || !query || !projectId || !this.openedFor || this.context() !== this.openedFor)
      return;
    if (Array.from(query).length > 200 || query.split(/\s+/).length > 20) {
      this.message.set('200文字・20語以内で入力してください。');
      return;
    }
    this.message.set('検索中…');
    this.pending = timer(250)
      .pipe(switchMap(() => this.http.post<SearchResult>('/api/item-search', { projectId, query })))
      .subscribe({
        next: (result) => {
          this.result.set(result);
          this.message.set(result.items.length ? '' : 'チケットが見つかりません。');
        },
        error: () => this.message.set('検索に失敗しました。もう一度入力してください。'),
      });
  }

  ngOnDestroy() {
    this.pending?.unsubscribe();
  }
}
