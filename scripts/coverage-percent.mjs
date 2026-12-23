/** Range check and rounding of coverage percents. What to do with a bad value is up to the caller. */
export function isPercent(value) {
  return Number.isFinite(value) && value >= 0 && value <= 100;
}

/** Rounds to one decimal place. */
export function roundPercent(value) {
  return Math.round(value * 10) / 10;
}
