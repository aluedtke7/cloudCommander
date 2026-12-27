import type { CancellablePromise } from "@wailsio/runtime";
import { SvelteMap } from "svelte/reactivity";
import { Service, type Function, type Usage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { errorText } from "../lib/format";

/** Each one takes several requests, and AWS allows few of them per second. */
const parallel = 3;

/** What triggers functions and how much memory they need, for those the user can see. */
export class Usages {
  #known = new SvelteMap<string, Usage>();
  #visible = new Map<string, Function>();
  #queue: Function[] = [];
  #active = new Map<string, CancellablePromise<Usage>>();

  constructor(readonly stageId: string) {}

  of({ arn }: Function): Usage | undefined {
    return this.#known.get(arn);
  }

  show(f: Function) {
    this.#visible.set(f.arn, f);
    if (!this.#known.has(f.arn)) this.#ask(f);
  }

  /** What scrolls out of view before its turn is not asked for. */
  hide({ arn }: Function) {
    this.#visible.delete(arn);
    this.#queue = this.#queue.filter((f) => f.arn !== arn);
  }

  /** Reads those again that the user can see, and the others once they come into view. */
  refresh() {
    for (const arn of [...this.#known.keys()]) if (!this.#visible.has(arn)) this.#known.delete(arn);
    for (const f of this.#visible.values()) this.#ask(f);
  }

  stop() {
    this.#queue = [];
    this.#visible.clear();
    for (const call of this.#active.values()) call.cancel();
    this.#active.clear();
  }

  #ask(f: Function) {
    if (this.#active.has(f.arn) || this.#queue.some((q) => q.arn === f.arn)) return;
    this.#queue.push(f);
    this.#next();
  }

  #next() {
    while (this.#active.size < parallel && this.#queue.length) this.#load(this.#queue.shift()!);
  }

  async #load(f: Function) {
    const call = Service.Usage(this.stageId, f);
    this.#active.set(f.arn, call);
    let usage: Usage;
    try {
      usage = await call;
    } catch (e) {
      const error = errorText(e);
      usage = { triggers: [], memory: 0, triggersError: error, memoryError: error };
    }
    if (this.#active.get(f.arn) !== call) return; // stopped
    this.#active.delete(f.arn);
    this.#known.set(f.arn, usage);
    this.#next();
  }
}
