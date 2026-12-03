/**
 * Parse `go tool cover -func` output into package (directory) averages.
 * Lines look like: path/to/file.go:12:	Func	88.9%
 * Package key = dirname of the file path. Skips the total line.
 */
export function parseGoCoverPackages(text, { maxPackages = 80 } = {}) {
  const sums = new Map();
  for (const raw of String(text).split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || /^total:/i.test(line)) continue;
    const m = /^(.+?):[0-9]+:\s+\S+\s+([0-9]+(?:\.[0-9]+)?)%$/.exec(line);
    if (!m) continue;
    const filePath = m[1];
    const percent = Number(m[2]);
    if (!Number.isFinite(percent) || percent < 0 || percent > 100) continue;
    const slash = Math.max(filePath.lastIndexOf('/'), filePath.lastIndexOf('\\'));
    const name = slash >= 0 ? filePath.slice(0, slash) : filePath;
    // Match BE maxCoveragePackageName (200 runes ≈ 200 UTF-16 code units for ASCII paths).
    if (!name || [...name].length > 200) continue;
    const cur = sums.get(name) || { sum: 0, n: 0 };
    cur.sum += percent;
    cur.n += 1;
    sums.set(name, cur);
  }
  const packages = [...sums.entries()]
    .map(([name, { sum, n }]) => ({
      name,
      percent: Math.round((sum / n) * 10) / 10,
    }))
    .sort((a, b) => a.name.localeCompare(b.name));
  if (packages.length > maxPackages) {
    return packages.slice(0, maxPackages);
  }
  return packages;
}
