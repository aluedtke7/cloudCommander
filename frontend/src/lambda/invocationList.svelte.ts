import type { CancellablePromise } from "@wailsio/runtime";
import { InvocationKind, Outcome, Service, type Invocation, type InvocationPage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
import { errorText } from "../lib/format";
import { boundsOf } from "../lib/period";
import type { Pane } from "../lib/workspace.svelte";

const pause = 60_000;
/** CloudWatch may deliver lines late, so a refresh looks back a little. */
const overlap = 30_000;

/** An invocation keeps its ID when AWS repeats it. */
export const keyOf = (i: Invocation) => `${i.requestId}|${i.ended}`;

export function isKind(i: Invocation, kind: InvocationKind): boolean {
  if (kind === InvocationKind.InvocationsFailed) return i.outcome !== Outcome.OutcomeEnded;
  return kind !== InvocationKind.InvocationsCold || i.init > 0;
}

/** A search goes on by itself until it has found this many more. */
const wantedHits = 50;
/** After this many invocations, the user decides whether a search goes on. */
const searchedAtOnce = 20_000;
/** So many pages of new ones at most, before the list begins anew. */
const refreshPages = 10;

type Matcher = (i: Invocation) => boolean;

/** The invocations of a function in a period, newest first. */
export class InvocationList {
  all = $state.raw<Invocation[]>([]);
  loading = $state(false);
  /** Whether it goes through older ones to find what the user wants to see. */
  searching = $state(false);
  error = $state("");
  /** Whether the log group does not exist, because the function has never run. */
  missing = $state(false);
  /** Where older ones continue, or empty if all are loaded. */
  #before = $state("");
  #range: Range = { hours: 0, from: null, to: null };
  #wanted: Matcher | undefined;
  /** How many hits there are in the whole period, if known. */
  #expected = Infinity;
  /** How many hits, or how many invocations, are enough for now. */
  #goal = { hits: 0, all: 0 };
  #call: CancellablePromise<InvocationPage> | undefined;
  #cancelNext = () => {};

  constructor(
    readonly stageId: string,
    readonly name: string,
    readonly group: string,
    readonly pane: Pick<Pane, "after">,
  ) {}

  /** Whether there are older ones that are not loaded. */
  get more(): boolean {
    return this.#before !== "";
  }

  async reload(range: Range) {
    this.#range = range;
    this.all = [];
    this.#before = "";
    this.#begin();
    const page = await this.#load(this.#start, this.#end);
    if (!page) return;
    this.all = page.invocations ?? [];
    this.#before = page.before ?? "";
    this.missing = page.missing;
    await this.#goOn();
  }

  /** Loads older ones, or searches them if the user only wants to see some. */
  async loadMore() {
    if (!this.more) return;
    this.#begin();
    if (this.#wanted) {
      this.#expected = Infinity; // the user wants to know it exactly
      await this.#goOn();
    } else if (await this.#loadOlder()) this.#plan();
  }

  /**
   * Looks for what the user wants to see, also among older ones, until it has
   * found as many as expected. Without a matcher, that is everything.
   */
  async look(wanted: Matcher | undefined, expected = Infinity) {
    this.#wanted = wanted;
    this.#expected = expected;
    this.#begin();
    // The first page may still be on its way, reload goes on by itself.
    if (this.more) await this.#goOn();
    else if (!wanted) this.searching = false;
  }

  /** Ends a search. What it has found stays. */
  pause() {
    this.stop();
    this.#plan();
  }

  /** Looks for new ones. */
  async refresh() {
    if (!this.all.length) return this.reload(this.#range);
    const since = new Date(new Date(this.all[0].ended).getTime() - overlap).toISOString();
    let found: Invocation[] = [];
    let before = this.#end;
    for (let n = 0; n < refreshPages && before; n++) {
      const page = await this.#load(since, before);
      if (!page) return;
      found = [...found, ...(page.invocations ?? [])];
      before = page.before ?? "";
    }
    if (before) {
      // There would be a gap between the new ones and the old ones.
      this.all = found;
      this.#before = before;
    } else {
      const start = new Date(this.#start);
      this.all = merge(this.all, found).filter((i) => new Date(i.ended) >= start);
    }
    this.#plan();
  }

  /** Looks for new ones, unless that would end a search. The next refresh finds them as well. */
  async refreshIfIdle() {
    if (!this.loading && !this.searching) await this.refresh();
  }

  stop() {
    this.#cancelNext();
    this.#call?.cancel();
    this.#call = undefined;
    this.loading = false;
    this.searching = false;
  }

  get #start(): string {
    return boundsOf(this.#range, Date.now()).from.toISOString();
  }

  get #end(): string {
    return boundsOf(this.#range, Date.now()).to.toISOString();
  }

  /** Whether the period is over, so that there will be no new ones. */
  get #over(): boolean {
    return new Date(this.#end).getTime() + overlap < Date.now();
  }

  get #hits(): number {
    return this.#wanted ? this.all.filter(this.#wanted).length : 0;
  }

  #begin() {
    this.#goal = { hits: this.#hits + wantedHits, all: this.all.length + searchedAtOnce };
  }

  /** Searches older ones as long as that is needed. */
  async #goOn() {
    while (this.#wanted && this.more && this.#hits < Math.min(this.#goal.hits, this.#expected) && this.all.length < this.#goal.all) {
      if (!(await this.#loadOlder(true))) return;
    }
    this.searching = false;
    this.#plan();
  }

  async #loadOlder(searching = false): Promise<boolean> {
    const page = await this.#load(this.#start, this.#before, searching);
    if (!page) return false;
    this.all = [...this.all, ...(page.invocations ?? [])];
    this.#before = page.before ?? "";
    return true;
  }

  #plan() {
    this.#cancelNext();
    if (this.#over && !this.error) return;
    this.#cancelNext = this.pane.after(pause, () => this.refresh());
  }

  /** Returns nothing if there was an error, or if something else is wanted by now. */
  async #load(since: string, before: string, searching = false): Promise<InvocationPage | undefined> {
    this.stop();
    const call = Service.Invocations(this.stageId, this.name, this.group, since, before);
    this.#call = call;
    this.loading = true;
    this.searching = searching;
    this.error = "";
    let page: InvocationPage | undefined;
    try {
      page = await call;
    } catch (e) {
      if (this.#call !== call) return undefined;
      this.error = errorText(e);
      this.searching = false;
      this.#plan();
    }
    if (this.#call !== call) return undefined;
    this.loading = false;
    return page;
  }
}

/** Joins two lists, newest first, without the ones that are in both. */
export function merge(a: Invocation[], b: Invocation[]): Invocation[] {
  const byKey = new Map([...a, ...b].map((i) => [keyOf(i), i]));
  return [...byKey.values()].sort((x, y) => new Date(y.ended).getTime() - new Date(x.ended).getTime());
}
