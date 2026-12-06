import { MAX_BREAKDOWN_ENTRIES, MAX_NAME_RUNES } from './coverage-limits.mjs';

/**
 * Summary of a breakdown for the upload CLI: stdout fields and stderr warnings,
 * so a partial breakdown is distinguishable from a complete one.
 */
export function breakdownReport({ packages, excluded, truncated }) {
  const warnings = [];
  if (excluded > 0) {
    warnings.push(`coverage breakdown: excluded ${excluded} names longer than ${MAX_NAME_RUNES} characters`);
  }
  if (truncated > 0) {
    warnings.push(`coverage breakdown: truncated ${truncated} lines to stay within ${MAX_BREAKDOWN_ENTRIES}`);
  }
  return {
    fields: {
      packagesSent: packages.length,
      packagesExcluded: excluded,
      packagesTruncated: truncated,
    },
    warnings,
  };
}
