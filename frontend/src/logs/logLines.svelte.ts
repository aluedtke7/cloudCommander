import type { CancellablePromise } from "@wailsio/runtime";
import type { LogSource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
import { Service as Logs, type Page, type Stream } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/logs";
import { errorText } from "../lib/format";
import type { Pane } from "../lib/workspace.svelte";
import { clean, level, merge, type LogLine } from "./lines";

/** AWS allows 10 requests per second for a whole account in some regions. */
export const maxStreams = 10;
const quick = 3_000;
const slow = 15_000;
/** For streams with more new lines than AWS returns at once. */
const catchUp = 1_000;
/** Without new lines for this long, the app asks less often. */
const quietAfter = 120_000;
/** Lines may arrive some time after a task has ended. */
const afterEnd = 60_000;
const maxLines = 50_000;

type Cursor = { index: number; stream: Stream; older: string; newer: string; oldest: number; complete: boolean };

/** What reads the lines that a LogView shows. */
export type LogReader = Pick<
  LogLines,
  | "sources" | "lines" | "error" | "loading" | "loadingOlder" | "live" | "trimmed"
  | "readable" | "followed" | "following" | "savable"
  | "start" | "stop" | "retry" | "setLive" | "loadOlder" | "hasOlder"
>;

/** The lines of one or more log streams, which it follows while something may still write to them. */
export class LogLines {
  sources = $state.raw<LogSource[]>([]);
  lines = $state.raw<LogLine[]>([]);
  error = $state("");
  /** True until the first answer. */
  loading = $state(true);
  loadingOlder = $state(false);
  /** False while the user has paused the log. */
  live = $state(true);
  /** Whether old lines were dropped to save memory. */
  trimmed = $state(false);
  /** Whether the streams can be saved as a whole. */
  readonly savable: boolean = true;
  /** The indexes of the sources that have older lines. */
  #older = $state.raw<number[]>([]);
  #cursors: Cursor[] = [];
  #calls = new Set<CancellablePromise<unknown>>();
  #cancelNext = () => {};
  #nextId = 0;
  #lastNews = Date.now();
  #stopped = false;
  /** Counts the polls, only the latest one may go on. */
  #generation = 0;

  constructor(
    readonly stageId: string,
    readonly findSources: () => CancellablePromise<LogSource[] | null>,
    /** When the last source ended, or undefined while one may still write. */
    readonly ended: () => Date | undefined,
    readonly pane: Pick<Pane, "after">,
  ) {}

  /** Whether there are older lines that are not loaded, from one source or from any. */
  hasOlder(source?: number): boolean {
    return !this.trimmed && (source === undefined ? this.#older.length > 0 : this.#older.includes(source));
  }

  /** Sources whose lines can be shown. */
  get readable(): LogSource[] {
    return this.sources.filter((s) => !s.problem);
  }

  /** The indexes of the sources whose lines are read. */
  get followed(): number[] {
    return this.sources.flatMap((s, index) => (s.problem ? [] : [index])).slice(0, maxStreams);
  }

  /** Whether new lines are still expected. */
  get following(): boolean {
    const ended = this.ended();
    return this.live && (!ended || Date.now() - ended.getTime() < afterEnd);
  }

  async start() {
    try {
      this.sources = (await this.#call(this.findSources())) ?? [];
    } catch (e) {
      if (this.#stopped) return;
      this.error = errorText(e);
      this.loading = false;
      return;
    }
    this.#cursors = this.followed.map((index) => {
      const { region, group, stream: name } = this.sources[index];
      return { index, stream: { region, group, name }, older: "", newer: "", oldest: Infinity, complete: false };
    });
    await this.#poll();
  }

  stop() {
    this.#stopped = true;
    this.#cancelNext();
    for (const call of this.#calls) call.cancel();
  }

  retry() {
    this.error = "";
    this.#cancelNext();
    if (this.sources.length) this.#poll();
    else this.start();
  }

  setLive(live: boolean) {
    this.live = live;
    this.#cancelNext();
    if (live) this.#poll();
  }

  /** Loads lines before the oldest one, from one source or from any. */
  async loadOlder(source?: number) {
    // The stream that reaches back the least would otherwise leave a gap.
    const [cursor] = this.#cursors
      .filter((c) => c.older && !c.complete && (source === undefined || c.index === source))
      .sort((a, b) => b.oldest - a.oldest);
    if (!cursor || this.loadingOlder) return;
    this.loadingOlder = true;
    try {
      const page = await this.#call(Logs.OlderThan(this.stageId, cursor.stream, cursor.older));
      cursor.older = page.older;
      cursor.complete = page.complete;
      this.#add(cursor, page, true);
    } catch (e) {
      if (!this.#stopped) this.error = errorText(e);
    }
    this.loadingOlder = false;
  }

  async #call<T>(call: CancellablePromise<T>): Promise<T> {
    this.#calls.add(call);
    try {
      return await call;
    } finally {
      this.#calls.delete(call);
    }
  }

  async #poll() {
    const generation = ++this.#generation;
    let behind = false;
    try {
      const pages = await Promise.all(this.#cursors.map((c) => this.#newer(c, generation)));
      if (this.#stopped || generation !== this.#generation) return;
      behind = pages.some((behind) => behind);
      this.error = "";
    } catch (e) {
      if (this.#stopped || generation !== this.#generation) return;
      this.error = errorText(e);
    }
    this.loading = false;
    if (!this.#cursors.length || !this.following) return;
    this.#cancelNext = this.pane.after(this.#pause(behind), () => this.#poll());
  }

  #pause(behind: boolean): number {
    if (this.error) return slow;
    if (behind) return catchUp;
    return Date.now() - this.#lastNews > quietAfter ? slow : quick;
  }

  /** Reads new lines, and returns whether there are more. */
  async #newer(cursor: Cursor, generation: number): Promise<boolean> {
    const first = !cursor.newer;
    const page = await this.#call(
      first ? Logs.Latest(this.stageId, cursor.stream) : Logs.NewerThan(this.stageId, cursor.stream, cursor.newer),
    );
    // A stream that does not exist yet is asked for its end again.
    if (page.missing || generation !== this.#generation) return false;
    cursor.newer = page.newer;
    if (first) {
      cursor.older = page.older;
      cursor.complete = page.complete;
    }
    this.#add(cursor, page, false);
    // The first page is the end of the stream.
    return !first && !page.complete && !!page.lines?.length;
  }

  #add(cursor: Cursor, page: Page, older: boolean) {
    const added = (page.lines ?? []).map((l) => {
      const message = clean(l.message);
      return { id: this.#nextId++, time: new Date(l.time).getTime(), message, source: cursor.index, level: level(message) };
    });
    if (added.length) {
      cursor.oldest = Math.min(cursor.oldest, added[0].time);
      if (!older) this.#lastNews = Date.now();
      const lines = merge(this.lines, added, older);
      this.trimmed ||= lines.length > maxLines;
      this.lines = lines.length > maxLines ? lines.slice(-maxLines) : lines;
    }
    this.#older = this.#cursors.filter((c) => c.older && !c.complete).map((c) => c.index);
  }
}
