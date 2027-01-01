import type { CancellablePromise } from "@wailsio/runtime";
import { Service, type AccessLog, type Request, type RequestPage, type RequestQuery, type StageName } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";
import { errorText } from "../lib/format";
import { boundsOf, isCustom } from "../lib/period";
import type { Pane } from "../lib/workspace.svelte";

const pause = 60_000;
/** CloudWatch may deliver entries late, so a refresh looks back a little. */
const overlap = 60_000;
/** So many pages of new ones at most, before the list begins anew. */
const refreshPages = 5;

/** The calls of an API stage in a period, newest first. */
export class RequestList {
  all = $state.raw<Request[]>([]);
  loading = $state(false);
  error = $state("");
  missing = $state(false);
  /** How many entries of the log were not in its format. */
  unreadable = $state(0);
  /** Where older ones continue, or empty if all are loaded. */
  #before = $state("");
  /** Until when the log was read, or empty if it was not. There may have been no such calls. */
  #read = "";
  #query: RequestQuery | undefined;
  #range: Range = { hours: 0, from: null, to: null };
  #call: CancellablePromise<RequestPage> | undefined;
  #cancelNext = () => {};

  constructor(
    readonly stageId: string,
    readonly stage: StageName,
    readonly log: AccessLog,
    readonly pane: Pick<Pane, "after">,
  ) {}

  /** Whether there are older ones that are not loaded. */
  get more(): boolean {
    return this.#before !== "";
  }

  /** Begins anew, for other calls or another period. */
  async reload(query: RequestQuery, range: Range) {
    this.#query = query;
    this.#range = range;
    this.all = [];
    this.#before = "";
    this.#read = "";
    this.unreadable = 0;
    const { from, to } = this.#bounds;
    if (await this.#append(from, to)) this.#read = to;
  }

  async loadMore() {
    if (this.more) await this.#append(this.#bounds.from, this.#before);
  }

  /** Looks for new ones. */
  async refresh() {
    if (!this.#query) return;
    if (!this.#read) return this.reload(this.#query, this.#range);
    const since = new Date(new Date(this.#read).getTime() - overlap).toISOString();
    const { to } = this.#bounds;
    let found: Request[] = [];
    let before = to;
    for (let n = 0; n < refreshPages && before; n++) {
      const page = await this.#load(since, before);
      if (!page) return;
      found = [...found, ...(page.requests ?? [])];
      before = page.before ?? "";
    }
    if (before) {
      // There would be a gap between the new ones and the old ones.
      this.all = merge(found, []);
      this.#before = before;
    } else {
      // Go writes the time in the zone of the computer, so the texts cannot be compared.
      const from = new Date(this.#bounds.from);
      this.all = merge(found, this.all).filter((r) => new Date(r.logged) >= from);
    }
    this.#read = to;
    this.#plan();
  }

  stop() {
    this.#cancelNext();
    this.#call?.cancel();
    this.#call = undefined;
    this.loading = false;
  }

  get #bounds(): { from: string; to: string } {
    const { from, to } = boundsOf(this.#range, Date.now());
    return { from: from.toISOString(), to: to.toISOString() };
  }

  async #append(since: string, before: string): Promise<boolean> {
    const page = await this.#load(since, before);
    if (!page) return false;
    this.all = merge(this.all, page.requests ?? []);
    this.#before = page.before ?? "";
    this.missing = page.missing;
    this.unreadable += page.unreadable;
    this.#plan();
    return true;
  }

  #plan() {
    this.#cancelNext();
    // There will be no new ones in a period that is over.
    if (isCustom(this.#range) && new Date(this.#bounds.to).getTime() + overlap < Date.now() && !this.error) return;
    this.#cancelNext = this.pane.after(pause, () => this.refresh());
  }

  /** Returns nothing if there was an error, or if something else is wanted by now. */
  async #load(since: string, before: string): Promise<RequestPage | undefined> {
    this.stop();
    const call = Service.Requests(this.stageId, this.stage, this.log, this.#query!, since, before);
    this.#call = call;
    this.loading = true;
    this.error = "";
    let page: RequestPage | undefined;
    try {
      page = await call;
    } catch (e) {
      if (this.#call !== call) return undefined;
      this.error = errorText(e);
      this.#plan();
    }
    if (this.#call !== call) return undefined;
    this.loading = false;
    return page;
  }
}

/** Joins two lists, newest first. Pages overlap, so some are in both. */
function merge(a: Request[], b: Request[]): Request[] {
  const byId = new Map([...a, ...b].map((r) => [r.id, r]));
  return [...byId.values()].sort((x, y) => new Date(y.logged).getTime() - new Date(x.logged).getTime());
}
