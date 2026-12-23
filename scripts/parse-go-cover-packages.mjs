/**
 * Parse `go tool cover -func` output into coverage breakdown lines.
 * Lines look like: path/to/file.go:12:	Func	88.9%
 * Each function percent is averaged per directory (dirname of the file path)
 * and per file (the path as printed). Skips the total line.
 */

import { MAX_BREAKDOWN_ENTRIES, MAX_NAME_RUNES } from './coverage-limits.mjs';
import { isPercent, roundPercent } from './coverage-percent.mjs';

function addSample(map, name, percent) {
  const cur = map.get(name) || { sum: 0, n: 0 };
  cur.sum += percent;
  cur.n += 1;
  map.set(name, cur);
}

function toSortedLines(map, kind) {
  return [...map.entries()]
    .map(([name, { sum, n }]) => ({
      name,
      percent: roundPercent(sum / n),
      kind,
    }))
    .sort((a, b) => a.name.localeCompare(b.name));
}

/**
 * @returns {{ packages: {name: string, percent: number, kind: 'directory'|'file'}[], excluded: number, truncated: number }}
 *   excluded = distinct directory/file names dropped for exceeding 200 characters;
 *   truncated = lines cut to stay within maxEntries (directories are kept first).
 */
export function parseGoCoverBreakdown(text, { maxEntries = MAX_BREAKDOWN_ENTRIES } = {}) {
  const dirs = new Map();
  const files = new Map();
  const excludedDirs = new Set();
  const excludedFiles = new Set();
  for (const raw of String(text).split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || /^total:/i.test(line)) continue;
    const m = /^(.+?):[0-9]+:\s+\S+\s+([0-9]+(?:\.[0-9]+)?)%$/.exec(line);
    if (!m) continue;
    const filePath = m[1];
    const percent = Number(m[2]);
    if (!isPercent(percent)) continue;
    const slash = Math.max(filePath.lastIndexOf('/'), filePath.lastIndexOf('\\'));
    const dir = slash >= 0 ? filePath.slice(0, slash) : filePath;
    if (dir && [...dir].length <= MAX_NAME_RUNES) addSample(dirs, dir, percent);
    else if (dir) excludedDirs.add(dir);
    if ([...filePath].length <= MAX_NAME_RUNES) addSample(files, filePath, percent);
    else excludedFiles.add(filePath);
  }
  const all = [...toSortedLines(dirs, 'directory'), ...toSortedLines(files, 'file')];
  const truncated = Math.max(0, all.length - maxEntries);
  return {
    packages: truncated > 0 ? all.slice(0, maxEntries) : all,
    excluded: excludedDirs.size + excludedFiles.size,
    truncated,
  };
}
