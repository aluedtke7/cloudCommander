export type Level = "error" | "warn";

/** A line of a log, with the index of the source it comes from. */
export type LogLine = { id: number; time: number; message: string; source: number; level?: Level };

/** Adds lines in the order of their time. Lines of the same time keep their order. */
export function merge(lines: LogLine[], added: LogLine[], atStart: boolean): LogLine[] {
  if (!added.length) return lines;
  const all = atStart ? [...added, ...lines] : [...lines, ...added];
  const sorted = all.every((l, i) => i === 0 || all[i - 1].time <= l.time);
  return sorted ? all : all.sort((a, b) => a.time - b.time);
}

// eslint-disable-next-line no-control-regex
const colours = /\u001b\[[0-9;?]*[A-Za-z]/g;

/** Removes what is meant for a terminal, and the line break at the end. */
export function clean(message: string): string {
  return message.replace(colours, "").replace(/[\r\n]+$/, "");
}

/** How loggers name a level: "level":"error", "level":50, level=error, [error], or ERROR on its own. */
const levelNames = [
  /"(?:level|severity|loglevel)"\s*:\s*"?(\w+)/i,
  /\b(?:level|severity|lvl)=["']?(\w+)/i,
  /\[(fatal|critical|crit|error|warn|warning|notice|info|debug|trace)\]/i,
  /\b(FATAL|CRITICAL|ERROR|WARN(?:ING)?|INFO|DEBUG|TRACE)\b/,
];

/** Finds out how serious a line is, from the way common logging libraries write it. */
export function level(message: string): Level | undefined {
  const start = message.slice(0, 300);
  let name: string | undefined;
  for (const pattern of levelNames) if ((name = pattern.exec(start)?.[1])) break;
  switch (name?.toUpperCase()) {
    case "FATAL":
    case "PANIC":
    case "CRITICAL":
    case "CRIT":
    case "ERROR":
    case "ERR":
    case "50": // pino and bunyan
    case "60":
      return "error";
    case "WARN":
    case "WARNING":
    case "40":
      return "warn";
  }
  return undefined;
}

/**
 * Finds the nearest line with one of the levels, before or after a position.
 * The line at the position itself does not count. Returns -1 if there is none.
 */
export function findLevel(lines: LogLine[], levels: Level[], from: number, direction: 1 | -1): number {
  const wanted = (l: LogLine | undefined) => !!l?.level && levels.includes(l.level);
  let i = from + direction;
  while (i >= 0 && i < lines.length && !wanted(lines[i])) i += direction;
  return wanted(lines[i]) ? i : -1;
}
