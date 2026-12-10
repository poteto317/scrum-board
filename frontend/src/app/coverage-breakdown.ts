import { CoveragePackage, CoveragePackageKind, CoverageRecord } from './api';

/** Rank of each kind; a Record so a new kind cannot be left out. */
const COVERAGE_KIND_RANK: Readonly<Record<CoveragePackageKind, number>> = {
  directory: 0,
  file: 1,
  component: 2,
};

/** Order of kind buttons and the fallback priority when picking a kind. */
export const COVERAGE_KIND_ORDER: readonly CoveragePackageKind[] = (
  Object.keys(COVERAGE_KIND_RANK) as CoveragePackageKind[]
).sort((a, b) => COVERAGE_KIND_RANK[a] - COVERAGE_KIND_RANK[b]);

/** True when the record has a breakdown (list uses packageCount; detail may only have packages). */
export function hasBreakdown(record: CoverageRecord): boolean {
  return (record.packageCount ?? 0) > 0 || packagesLoaded(record);
}

export function packagesLoaded(record: CoverageRecord): boolean {
  return (record.packages?.length ?? 0) > 0;
}

/** List row that still needs GET-by-id before the panel can render. */
export function needsBreakdownFetch(record: CoverageRecord): boolean {
  return (record.packageCount ?? 0) > 0 && !packagesLoaded(record);
}

/**
 * Candidate row for the breakdown panel (selection if listed+hasBreakdown,
 * otherwise newest with breakdown). Payload may still need fetching — callers
 * gate display with packagesLoaded / needsBreakdownFetch.
 */
export function pickBreakdownRecord(
  items: readonly CoverageRecord[],
  selectedId: number | null,
): CoverageRecord | null {
  if (selectedId != null) {
    const selected = items.find((row) => row.id === selectedId);
    if (selected && hasBreakdown(selected)) return selected;
  }
  return items.find(hasBreakdown) ?? null;
}

export function availableKinds(record: CoverageRecord | null): CoveragePackageKind[] {
  if (!record) return [];
  const present = new Set((record.packages ?? []).map((pkg) => pkg.kind));
  return COVERAGE_KIND_ORDER.filter((kind) => present.has(kind));
}

export function pickKind(
  record: CoverageRecord | null,
  selectedKind: CoveragePackageKind | null,
): CoveragePackageKind | null {
  const kinds = availableKinds(record);
  if (selectedKind != null && kinds.includes(selectedKind)) return selectedKind;
  return kinds[0] ?? null;
}

export function breakdownRows(
  record: CoverageRecord | null,
  kind: CoveragePackageKind | null,
): CoveragePackage[] {
  if (!record || kind == null) return [];
  return (record.packages ?? [])
    .filter((pkg) => pkg.kind === kind)
    .sort((a, b) => a.name.localeCompare(b.name));
}
