import type { CancellablePromise } from "@wailsio/runtime";
import {
  Service,
  type Execution,
  type Filter,
  type TaskSummary,
} from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";
import { errorText } from "../lib/format";
import type { Pane } from "../lib/workspace.svelte";
import { matches, matchesSummary, merge, needsInput, needsSummary, period, reloadUntil } from "./filter";
import { Inputs } from "./inputs.svelte";

/** More rows load on request only. */
const batch = 1000;
/** How long the user must not type before the search starts. */
export const typingPause = 750;
/** Go reads four histories at a time, more requests would only wait there. */
const parallelTasks = 6;

export type TaskState = { summary?: TaskSummary; error?: string };

/** The executions of a state machine in a stage, with the filter of the user. */
export class ExecutionList {
  filter = $state.raw<Filter>()!;
  executions = $state.raw<Execution[]>([]);
  loading = $state(false);
  error = $state("");
  updated = $state<Date>();
  scrollTop = 0;
  /** ARN of the execution in the preview. */
  selected = $state("");

  /** Continues the list, empty if it is complete. */
  #next = $state("");
  #refreshing = $state(false);
  #limit = batch;
  #inputs: Inputs;
  #tasks = $state.raw(new Map<string, TaskState>());
  #queue: Execution[] = [];
  #active = new Map<string, CancellablePromise<TaskSummary>>();
  #call?: CancellablePromise<unknown>;
  #generation = 0;
  /** The pane of the view that shows the list. */
  #pane?: Pick<Pane, "after">;
  #cancelNext = () => {};
  #saving = 0;
  #typing = 0;
  /** False while no view shows the list. */
  #shown = false;
  /** Whether a view has the list. Another one needs its own, with its own selection. */
  taken = false;

  constructor(
    readonly stageId: string,
    readonly stateMachine: string,
  ) {
    this.#inputs = new Inputs(stageId, (e) => {
      if (needsSummary(this.filter) && this.#matches(e)) this.check(e);
    });
  }

  // These are no $derived fields: Svelte stops updating those once the view that
  // has created the list is closed, but the list is used again on the way back.
  get more(): boolean {
    return this.#next !== "" && !this.loading;
  }

  /** Whether there may be executions the list has not loaded yet. */
  get incomplete(): boolean {
    return this.#next !== "" || (this.loading && !this.#refreshing);
  }

  /** Rows that match everything that is known without reading their histories. */
  get candidates(): Execution[] {
    return this.executions.filter((e) => this.#matches(e));
  }

  #matches(e: Execution): boolean {
    return matches(e, this.filter, this.#inputs.text(e));
  }

  /** Rows that match only if the search finds something in their input. */
  get #undecided(): Execution[] {
    return this.filter?.search.trim() ? this.executions.filter((e) => needsInput(e, this.filter)) : [];
  }

  /** The number of rows whose inputs the search still needs. */
  get unsearched(): number {
    return this.#undecided.filter((e) => !this.#inputs.settled(e)).length;
  }

  /** The number of rows whose inputs could not be read. */
  get unreadable(): number {
    return this.#undecided.filter((e) => this.#inputs.failed(e)).length;
  }

  /** Reads the inputs again that could not be read. */
  retryInputs() {
    this.#inputs.forgetFailed();
    this.#checkAll();
  }

  get visible(): Execution[] {
    if (!this.filter || !needsSummary(this.filter)) return this.candidates;
    return this.candidates.filter((e) => {
      const summary = this.tasks(e)?.summary;
      return summary && matchesSummary(summary, this.filter);
    });
  }

  /** The number of rows whose histories the filter still needs. */
  get unchecked(): number {
    if (!this.filter || !needsSummary(this.filter)) return 0;
    return this.candidates.filter((e) => !this.tasks(e)).length;
  }

  /** Starts to load and keeps the list current until stop is called. */
  async start(pane: Pick<Pane, "after">) {
    this.#pane = pane;
    this.#shown = true;
    this.filter ??= await Service.Filter(this.stageId, this.stateMachine);
    if (!this.#shown) return;
    if (!this.executions.length) return this.reload();
    this.#checkAll(); // goes on where stop has ended it
    if (!this.#settled) await this.refresh();
  }

  stop() {
    this.#shown = false;
    this.taken = false;
    this.#generation++;
    clearTimeout(this.#typing);
    this.#cancelNext();
    this.#call?.cancel();
    this.#queue = [];
    for (const call of this.#active.values()) call.cancel();
    this.#active.clear();
    this.#inputs.stop();
    this.loading = false;
  }

  /** Searches for a text once the user has stopped typing. */
  search(text: string) {
    clearTimeout(this.#typing);
    this.#typing = window.setTimeout(() => this.setFilter({ search: text }), typingPause);
  }

  async setFilter(change: Partial<Filter>) {
    const old = this.filter;
    this.filter = { ...old, ...change };
    // Rows that still matter come first.
    const matching = (e: Execution) => Number(this.#matches(e));
    this.#queue.sort((a, b) => matching(b) - matching(a));
    // The search only narrows down what is there.
    const server = (["hours", "from", "to"] as const).some((key) => this.filter[key] !== old[key]) ||
      this.#status(this.filter) !== this.#status(old);
    // The user may still be typing, and only the last filter counts.
    clearTimeout(this.#saving);
    this.#saving = window.setTimeout(() => {
      Service.SaveFilter(this.stageId, this.stateMachine, this.filter).catch((e) => (this.error = errorText(e)));
    }, 300);
    if (server) await this.reload();
    else this.#checkAll();
  }

  async reload() {
    this.#limit = batch;
    this.executions = [];
    await this.#load("", () => false);
  }

  async loadMore() {
    this.#limit += batch;
    await this.#load(this.#next, () => false);
  }

  /** Looks for new executions, and for the end of running ones. */
  async refresh() {
    const until = reloadUntil(this.executions);
    await this.#load("", (page) => page.some((e) => time(e) <= until));
  }

  /** AWS filters by one status, more are filtered here. */
  #status(filter: Filter) {
    return filter.statuses?.length === 1 ? filter.statuses[0] : ExecutionStatus.$zero;
  }

  async #load(next: string, enough: (page: Execution[]) => boolean) {
    const generation = ++this.#generation;
    const refreshing = next === "" && this.executions.length > 0;
    const { since, until } = period(this.filter, Date.now());
    this.#cancelNext();
    this.#call?.cancel();
    this.#refreshing = refreshing;
    this.loading = true;
    this.error = "";
    const seen = new Set<string>();
    let covered = Infinity;
    try {
      do {
        const call = Service.Executions(
          this.stageId,
          this.stateMachine,
          this.#status(this.filter),
          new Date(since).toISOString(),
          until === undefined ? null : new Date(until).toISOString(),
          next,
        );
        this.#call = call;
        const page = await call;
        if (generation !== this.#generation) return;
        const found = page.executions ?? [];
        next = page.next;
        for (const e of found) seen.add(e.arn);
        covered = next === "" ? -Infinity : Math.min(covered, ...found.map(time));
        this.executions = merge(this.executions, found, since);
        if (!refreshing || next === "") this.#next = next;
        this.#checkAll();
        if (refreshing && enough(found)) break;
      } while (next !== "" && (refreshing || this.executions.length < this.#limit));
      // With a status filter, AWS leaves out executions that have moved on.
      if (refreshing) this.executions = this.executions.filter((e) => seen.has(e.arn) || time(e) < covered);
      this.updated = new Date();
    } catch (e) {
      if (generation !== this.#generation) return;
      this.error = errorText(e);
    }
    this.loading = false;
    this.#plan();
  }

  get #running(): boolean {
    return this.executions.some((e) => e.status === ExecutionStatus.ExecutionStatusRunning);
  }

  /** Nothing can change any more: the period is over and everything has ended. */
  get #settled(): boolean {
    const { until = Infinity } = period(this.filter, Date.now());
    return until < Date.now() && !this.#running && !this.more;
  }

  #plan() {
    this.#cancelNext();
    if (this.#settled) return;
    // A period in the past is behind all newer executions, reading it takes longer.
    const quick = this.#running && !this.filter.from;
    this.#cancelNext = this.#pane!.after(quick ? 10_000 : 60_000, () => this.refresh());
  }

  tasks(e: Execution): TaskState | undefined {
    return this.#tasks.get(key(e));
  }

  /** Asks for the ECS tasks of an execution, once it is on the screen. */
  check(e: Execution) {
    const known = this.#tasks.get(key(e));
    // Tasks may still run if the execution did not wait for them.
    const open =
      e.status === ExecutionStatus.ExecutionStatusRunning || [...(known?.summary?.steps ?? []), ...(known?.summary?.executions ?? [])].some((s) => s.counts.running > 0);
    if (this.#active.has(e.arn) || this.#queue.some((q) => q.arn === e.arn)) return;
    if (known && !open) return;
    this.#queue.push(e);
    this.#work();
  }

  /** Some filters need to know what every row has started, or its input. */
  #checkAll() {
    this.#inputs.want(this.#undecided);
    if (needsSummary(this.filter)) for (const e of this.candidates) this.check(e);
  }

  #work() {
    while (this.#queue.length && this.#active.size < parallelTasks) {
      const e = this.#queue.shift()!;
      const call = Service.Tasks(this.stageId, e);
      this.#active.set(e.arn, call);
      const store = (state: TaskState) => {
        if (this.#active.get(e.arn) !== call) return; // stopped in the meantime
        this.#active.delete(e.arn);
        this.#tasks = new Map(this.#tasks).set(key(e), state);
        this.#work();
      };
      call.then(
        (summary) => store({ summary }),
        (error) => store({ error: errorText(error) }),
      );
    }
  }
}

/** The result for a running execution is replaced once it has ended. */
function key(e: Execution): string {
  return `${e.arn}|${e.status}|${e.redrives}`;
}

function time(e: Execution): number {
  return new Date(e.started).getTime();
}

const recent = new Map<string, ExecutionList>();

/** Returns the list of a state machine for a view. Recent ones are kept for the way back. */
export function executionList(stageId: string, stateMachine: string): ExecutionList {
  const id = `${stageId}|${stateMachine}`;
  const known = recent.get(id);
  const list = known && !known.taken ? known : new ExecutionList(stageId, stateMachine);
  list.taken = true;
  recent.delete(id);
  recent.set(id, list);
  if (recent.size > 8) recent.delete(recent.keys().next().value!);
  return list;
}

/** Makes the next view of a state machine load its list anew. A refresh does not read older executions again. */
export function forgetList(stageId: string, stateMachine: string) {
  recent.delete(`${stageId}|${stateMachine}`);
}
