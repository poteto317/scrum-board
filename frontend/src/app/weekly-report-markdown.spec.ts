import { describe, expect, it } from 'vitest';
import { weeklyReportMarkdown } from './weekly-report-markdown';

describe('weeklyReportMarkdown', () => {
  it('renders three sections', () => {
    const md = weeklyReportMarkdown({
      weekStart: '2026-11-29',
      fields: { accomplishments: 'ship', nextWeek: 'plan', blockers: '' },
    });
    expect(md).toContain('# 週報');
    expect(md).toContain('## やったこと');
    expect(md).toContain('ship');
    expect(md).toContain('## 次週');
    expect(md).toContain('plan');
    expect(md).toContain('## 困りごと');
  });
});