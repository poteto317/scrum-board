import { DatePipe, DecimalPipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, signal } from '@angular/core';
import { CoveragePackageKind, CoverageRecord } from './api';
import { availableKinds, breakdownRows, pickKind } from './coverage-breakdown';
import { COVERAGE_TIME_FORMAT } from './coverage-time';

export const COVERAGE_KIND_LABEL: Readonly<Record<CoveragePackageKind, string>> = {
  directory: 'ディレクトリ',
  file: 'ファイル',
  component: 'コンポーネント',
};

/** Breakdown of one coverage record, switchable by unit (directory / file / component). */
@Component({
  selector: 'app-coverage-breakdown-panel',
  imports: [DatePipe, DecimalPipe],
  templateUrl: './coverage-breakdown-panel.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './coverage-breakdown-panel.css',
})
export class CoverageBreakdownPanel {
  readonly record = input.required<CoverageRecord>();

  readonly timeFormat = COVERAGE_TIME_FORMAT;
  readonly kindLabel = COVERAGE_KIND_LABEL;
  /** Requested kind only; the shown kind falls back when the record lacks it. */
  private readonly selectedKind = signal<CoveragePackageKind | null>(null);
  readonly kinds = computed(() => availableKinds(this.record()));
  readonly kind = computed(() => pickKind(this.record(), this.selectedKind()));
  readonly rows = computed(() => breakdownRows(this.record(), this.kind()));

  selectKind(kind: CoveragePackageKind) {
    this.selectedKind.set(kind);
  }
}
