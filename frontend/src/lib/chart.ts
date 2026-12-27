/** A number at a time, in milliseconds since 1970. */
export type Point = { at: number; value: number };
/** A line of a chart. The step is the time between two numbers in seconds. */
export type Line = { points: Point[]; step: number };

/** Returns round numbers for an axis that covers all values. Counts have no fractions. */
export function ticks(least: number, most: number, whole: boolean): number[] {
  const range = most - least || (whole ? 1 : Math.abs(most) || 1);
  const rough = range / 3;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = Math.max(whole ? 1 : 0, [1, 2, 5, 10].map((n) => n * power).find((n) => n >= rough * (1 - 1e-9))!);
  const first = Math.floor(least / step + 1e-9);
  const last = Math.max(first + 1, Math.ceil(most / step - 1e-9));
  // Multiplying leaves tiny errors, such as 0.30000000000000004.
  return Array.from({ length: last - first + 1 }, (_, i) => Number(((first + i) * step).toPrecision(12)));
}

/** Gives values their times. Where one is missing, there is no point. */
export function toPoints(values: (number | null)[] | null | undefined, start: string, step: number): Point[] {
  const begin = new Date(start).getTime();
  return (values ?? []).flatMap((value, i) => (value === null ? [] : [{ at: begin + i * step * 1000, value }]));
}

/** Whether something is missing between two points. */
const isGap = (from: Point | undefined, to: Point, step: number) => !from || to.at - from.at > step * 1500;

/** Returns the path of a line. Where numbers are missing there is a gap, and one on its own is a dot. */
export function linePath({ points, step }: Line, x: (at: number) => number, y: (value: number) => number): string {
  return points
    .map((p, i) => {
      const begins = isGap(points[i - 1], p, step);
      const ends = !points[i + 1] || isGap(p, points[i + 1], step);
      return `${begins ? "M" : "L"}${x(p.at).toFixed(1)} ${y(p.value).toFixed(1)}${begins && ends ? "h.01" : ""}`;
    })
    .join("");
}

/** Puts lines on top of each other. Each gets the sum of those below it as its base. A missing number counts as 0. */
export function stack(lines: Line[]): (Line & { base: Point[] })[] {
  const times = [...new Set(lines.flatMap((l) => l.points.map((p) => p.at)))].sort((a, b) => a - b);
  let below = times.map((at) => ({ at, value: 0 }));
  return lines.map(({ points, step }) => {
    const values = new Map(points.map((p) => [p.at, p.value]));
    const base = below;
    below = base.map(({ at, value }) => ({ at, value: value + (values.get(at) ?? 0) }));
    return { points: below, step, base };
  });
}

/** Returns the outline of the area between a line and its base. */
export function areaPath(points: Point[], base: Point[], x: (at: number) => number, y: (value: number) => number): string {
  if (!points.length) return "";
  const corner = (p: Point) => `${x(p.at).toFixed(1)} ${y(p.value).toFixed(1)}`;
  return `M${[...points, ...base.toReversed()].map(corner).join("L")}Z`;
}

/** Returns the number for a time: the last one before, unless that is about an earlier step. */
export function valueAt({ points, step }: Line, at: number): number | undefined {
  const point = points.findLast((p) => p.at <= at);
  return point && at - point.at < step * 1000 ? point.value : undefined;
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;
const timeSteps = [minute, 5 * minute, 10 * minute, 15 * minute, 30 * minute, hour, 2 * hour, 3 * hour, 6 * hour, 12 * hour, day, 2 * day, 7 * day, 14 * day, 28 * day];

/** Returns at most count round times. The offset is that of the local time from UTC, so that days begin at midnight. */
export function timeTicks(start: number, end: number, count: number, offset: number): number[] {
  const step = timeSteps.find((s) => (end - start) / s <= Math.max(1, count)) ?? timeSteps.at(-1)!;
  const first = Math.ceil((start + offset) / step) * step - offset;
  return Array.from({ length: Math.max(0, Math.floor((end - first) / step) + 1) }, (_, i) => first + i * step);
}
