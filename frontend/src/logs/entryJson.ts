/** Text around the JSON of a log entry, and the JSON itself. */
export type EntryJson = { before: string; json: string; after: string };

/** Entries are up to 1 MB long. More places to begin at are not worth the time. */
const maxStarts = 50;

/** Finds the first JSON object in a log entry, or a list that is the whole entry or holds objects. */
export function findJson(message: string): EntryJson | undefined {
  const starts = /[{[]/g;
  for (let n = 0, match = starts.exec(message); match && n < maxStarts; n++, match = starts.exec(message)) {
    const end = endOf(message, match.index);
    if (end === undefined) continue;
    const json = message.slice(match.index, end);
    const [before, after] = [message.slice(0, match.index).trim(), message.slice(end).trim()];
    if (isWorthShowing(json, !before && !after)) return { before, json, after };
  }
  return undefined;
}

/** A list such as [7] is more likely the name of a thread. */
function isWorthShowing(json: string, whole: boolean): boolean {
  try {
    const value: unknown = JSON.parse(json);
    if (!Array.isArray(value)) return Object.keys(value as object).length > 0;
    return value.length > 0 && (whole || value.some((v) => typeof v === "object" && v !== null));
  } catch {
    return false;
  }
}

/** Finds the bracket that closes the one at start. Brackets in strings do not count. */
function endOf(text: string, start: number): number | undefined {
  let depth = 0;
  let quoted = false;
  for (let i = start; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c === "\\") i++;
      else if (c === '"') quoted = false;
    } else if (c === '"') quoted = true;
    else if (c === "{" || c === "[") depth++;
    else if ((c === "}" || c === "]") && --depth === 0) return i + 1;
  }
  return undefined;
}
