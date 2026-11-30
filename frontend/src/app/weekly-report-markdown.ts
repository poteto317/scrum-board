import type { WeeklyReport, WeeklyReportFields } from './api';
import { weekRangeLabel } from './weekly-report-week';

export function weeklyReportMarkdown(report: WeeklyReport): string {
  const range = weekRangeLabel(report.weekStart);
  const f: WeeklyReportFields = report.fields;
  return [
    `# 週報 (${range})`,
    '',
    '## やったこと',
    '',
    f.accomplishments || '（なし）',
    '',
    '## 次週',
    '',
    f.nextWeek || '（なし）',
    '',
    '## 困りごと',
    '',
    f.blockers || '（なし）',
    '',
  ].join('\n');
}

export function downloadWeeklyReportMarkdown(report: WeeklyReport): void {
  const text = weeklyReportMarkdown(report);
  const blob = new Blob([text], { type: 'text/markdown;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `weekly-report-${report.weekStart}.md`;
  a.click();
  URL.revokeObjectURL(url);
}