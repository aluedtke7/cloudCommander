/** Returns round numbers for an axis from 0 to at least the given value. */
export function ticks(most: number): number[] {
  const rough = Math.max(most, 1) / 3;
  const power = 10 ** Math.floor(Math.log10(rough));
  // Counts have no fractions.
  const step = Math.max(1, [1, 2, 5, 10].map((n) => n * power).find((n) => n >= rough)!);
  return Array.from({ length: Math.ceil(Math.max(most, 1) / step) + 1 }, (_, i) => i * step);
}

/** Returns the path of a line. Without a value there is a gap, and a value on its own is a dot. */
export function linePath(values: (number | null)[], x: (i: number) => number, y: (value: number) => number): string {
  const missing = (i: number) => (values[i] ?? null) === null;
  return values
    .map((v, i) => (v === null ? "" : `${missing(i - 1) ? "M" : "L"}${x(i).toFixed(1)} ${y(v).toFixed(1)}${missing(i - 1) && missing(i + 1) ? "h.01" : ""}`))
    .join("");
}
