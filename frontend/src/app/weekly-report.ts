import {
  Component,
  DestroyRef,
  OnInit,
  inject,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { finalize } from 'rxjs';
import { Api, WeeklyReport, WeeklyReportFields } from './api';
import { errorMessage } from './api-error';
import { downloadWeeklyReportMarkdown } from './weekly-report-markdown';
import { addWeeks, sundayWeekStart, weekRangeLabel } from './weekly-report-week';

const emptyFields = (): WeeklyReportFields => ({
  accomplishments: '',
  nextWeek: '',
  blockers: '',
});

@Component({
  selector: 'app-weekly-report',
  imports: [RouterLink, FormsModule],
  templateUrl: './weekly-report.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './weekly-report.css',
})
export class WeeklyReportPage implements OnInit {
  private readonly api = inject(Api);
  private readonly destroyRef = inject(DestroyRef);

  readonly weekStart = signal(sundayWeekStart());
  readonly fields = signal<WeeklyReportFields>(emptyFields());
  readonly suggestions = signal<{ number: number; title: string }[]>([]);
  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly loadError = signal('');
  readonly saveError = signal('');
  readonly saveOk = signal(false);

  private loadGen = 0;

  ngOnInit() {
    this.load();
    this.destroyRef.onDestroy(() => {
      this.loadGen++;
    });
  }

  weekLabel(): string {
    return weekRangeLabel(this.weekStart());
  }

  prevWeek() {
    if (this.loading() || this.saving()) return;
    this.weekStart.set(addWeeks(this.weekStart(), -1));
    this.load();
  }

  nextWeek() {
    if (this.loading() || this.saving()) return;
    this.weekStart.set(addWeeks(this.weekStart(), 1));
    this.load();
  }

  load() {
    const gen = ++this.loadGen;
    this.loading.set(true);
    this.loadError.set('');
    this.saveOk.set(false);
    const ws = this.weekStart();
    this.api
      .getWeeklyReport(ws)
      .pipe(
        finalize(() => {
          if (gen === this.loadGen) {
            this.loading.set(false);
          }
        }),
      )
      .subscribe({
        next: (report) => {
          if (gen !== this.loadGen) return;
          this.fields.set({ ...report.fields });
        },
        error: (err) => {
          if (gen !== this.loadGen) return;
          this.loadError.set(errorMessage(err, '読み込みに失敗しました。'));
        },
      });
    this.api.listWeeklyReportSuggestions(ws).subscribe({
      next: (body) => {
        if (gen !== this.loadGen) return;
        this.suggestions.set(body.suggestions ?? []);
      },
      error: () => {
        if (gen !== this.loadGen) return;
        this.suggestions.set([]);
      },
    });
  }

  save() {
    if (this.loading() || this.saving()) return;
    this.saving.set(true);
    this.saveError.set('');
    this.saveOk.set(false);
    const ws = this.weekStart();
    const fields = this.fields();
    this.api
      .putWeeklyReport(ws, fields)
      .pipe(finalize(() => this.saving.set(false)))
      .subscribe({
        next: (report) => {
          this.fields.set({ ...report.fields });
          this.saveOk.set(true);
        },
        error: (err) => this.saveError.set(errorMessage(err, '保存に失敗しました。')),
      });
  }

  patchField(key: keyof WeeklyReportFields, value: string) {
    this.fields.set({ ...this.fields(), [key]: value });
  }

  insertSuggestion(title: string) {
    const cur = this.fields().accomplishments.trim();
    const line = `- ${title}`;
    const next = cur ? `${cur}\n${line}` : line;
    this.fields.set({ ...this.fields(), accomplishments: next });
  }

  downloadMd() {
    const report: WeeklyReport = {
      weekStart: this.weekStart(),
      fields: this.fields(),
    };
    downloadWeeklyReportMarkdown(report);
  }
}
