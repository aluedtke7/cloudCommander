import type { Series, Widget } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/dashboards";

/** How the app shows the numbers of a widget. It turns bars, pies and gauges into bars, which are easier to compare. */
export function lookOf({ view }: Pick<Widget, "view">): "chart" | "numbers" | "bars" {
  if (view === "singleValue") return "numbers";
  return ["bar", "pie", "gauge", "table"].includes(view) ? "bars" : "chart";
}

/** The number that stands for a line: the latest one. */
export const latest = ({ points }: Pick<Series, "points">): number | undefined => points?.at(-1)?.value;

/** The address of a dashboard in the AWS console. */
export function consoleUrl(region: string, name: string): string {
  const [domain, console] = region.startsWith("cn-") ? ["amazonaws.cn", "console"] : region.startsWith("us-gov-") ? ["amazonaws-us-gov.com", "console"] : ["aws.amazon.com", `${region}.console`];
  return `https://${console}.${domain}/cloudwatch/home?region=${region}#dashboards/dashboard/${encodeURIComponent(name)}`;
}

/** Sorts widgets as people read them, for places where they stand below each other. */
export function inReadingOrder(widgets: Widget[]): Widget[] {
  return [...widgets].sort((a, b) => a.y - b.y || a.x - b.x);
}

/** The column of a table with the longest text. */
export function widestColumn(rows: string[][]): number {
  const longest: number[] = [];
  for (const row of rows) row.forEach((cell, n) => (longest[n] = Math.max(longest[n] ?? 0, cell.length)));
  return longest.indexOf(Math.max(...longest));
}
