/** A part of a line. */
export type Span = { text: string; style?: "strong" | "em" | "code"; link?: string; button?: boolean };
export type Block =
  | { kind: "heading"; level: number; spans: Span[] }
  | { kind: "paragraph"; spans: Span[] }
  | { kind: "list"; ordered: boolean; items: Span[][] }
  | { kind: "code"; text: string }
  | { kind: "table"; head: Span[][]; rows: Span[][][] }
  | { kind: "rule" };

/** CloudWatch also has [button:Text](address), with a style such as button:primary in front of the text. */
const inline = /`([^`]+)`|\*\*(.+?)\*\*|__(.+?)__|\*([^*\s][^*]*)\*|\[(button(?::primary)?:)?([^\]]*)\]\(\s*<?([^)\s>]+)>?[^)]*\)/g;

/** Only web pages may open. The text comes from AWS, where others may have written it. */
const isPage = (url: string) => /^https?:\/\//i.test(url);

export function spans(text: string): Span[] {
  const found: Span[] = [];
  let from = 0;
  for (const match of text.matchAll(inline)) {
    if (match.index > from) found.push({ text: text.slice(from, match.index) });
    const [whole, code, bold, underlined, italic, button, label, link] = match;
    if (code) found.push({ text: code, style: "code" });
    else if (bold ?? underlined) found.push({ text: (bold ?? underlined)!, style: "strong" });
    else if (italic) found.push({ text: italic, style: "em" });
    else found.push({ text: label || link, ...(isPage(link) && { link, ...(button && { button: true }) }) });
    from = match.index + whole.length;
  }
  if (from < text.length) found.push({ text: text.slice(from) });
  return found;
}

const cells = (line: string) => line.trim().replace(/^\||\|$/g, "").split("|").map((cell) => spans(cell.trim()));
const item = /^\s*(?:[-*+]|(\d+)[.)])\s+(.*)$/;

/** Reads the Markdown that people use in dashboards. Everything else stays plain text, HTML included. */
export function readMarkdown(text: string): Block[] {
  const blocks: Block[] = [];
  const lines = text.split(/\r?\n/);
  let paragraph: string[] = [];
  const finish = () => {
    if (paragraph.length) blocks.push({ kind: "paragraph", spans: spans(paragraph.join(" ")) });
    paragraph = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const heading = /^\s{0,3}(#{1,6})\s+(.*?)\s*#*$/.exec(line);
    const listed = item.exec(line);
    if (/^\s*```/.test(line)) {
      finish();
      const end = lines.findIndex((l, n) => n > i && /^\s*```/.test(l));
      const last = end < 0 ? lines.length : end;
      blocks.push({ kind: "code", text: lines.slice(i + 1, last).join("\n") });
      i = last;
    } else if (heading) {
      finish();
      blocks.push({ kind: "heading", level: heading[1].length, spans: spans(heading[2]) });
    } else if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(line)) {
      finish();
      blocks.push({ kind: "rule" });
    } else if (listed) {
      finish();
      const ordered = !!listed[1];
      const items: Span[][] = [];
      for (let next: RegExpExecArray | null = listed; next && !!next[1] === ordered; next = item.exec(lines[++i] ?? "")) items.push(spans(next[2]));
      i--;
      blocks.push({ kind: "list", ordered, items });
    } else if (line.includes("|") && /^[\s|:-]*-[\s|:-]*$/.test(lines[i + 1] ?? "") && lines[i + 1].includes("|")) {
      finish();
      const head = cells(line);
      const rows: Span[][][] = [];
      for (i += 2; lines[i]?.includes("|"); i++) rows.push(cells(lines[i]));
      i--;
      blocks.push({ kind: "table", head, rows });
    } else if (line.trim()) paragraph.push(line.trim());
    else finish();
  }
  finish();
  return blocks;
}

/** Whether a text is only a heading for the widgets below it. Some people write headings as a bold line. */
export function isHeading(text: string): boolean {
  const blocks = readMarkdown(text).filter((b) => b.kind !== "rule");
  const bold = blocks.length === 1 && blocks[0].kind === "paragraph" && blocks[0].spans.every((s) => s.style === "strong");
  return bold || (blocks.length > 0 && blocks.every((b) => b.kind === "heading"));
}
