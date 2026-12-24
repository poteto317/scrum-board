import { isPercent, roundPercent } from './coverage-percent.mjs';

/**
 * Parse `go tool cover -func` output for the total statement coverage percent.
 * Expects a line like: total: (statements) 45.2%
 */
export function parseGoCoverTotal(text) {
  const lines = String(text).split(/\r?\n/);
  for (let i = lines.length - 1; i >= 0; i--) {
    const line = lines[i].trim();
    const m = /^total:\s*\(statements\)\s*([0-9]+(?:\.[0-9]+)?)%$/.exec(line);
    if (!m) continue;
    const percent = Number(m[1]);
    if (!isPercent(percent)) {
      throw new Error(`invalid total percent in cover output: ${line}`);
    }
    return roundPercent(percent);
  }
  throw new Error('go cover total line not found (expected "total: (statements) XX.X%")');
}
