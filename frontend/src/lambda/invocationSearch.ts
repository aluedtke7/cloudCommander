import { Service, type Call, type FoundInvocation } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { Loader } from "../lib/loader.svelte";
import type { Pane } from "../lib/workspace.svelte";

const pause = 5_000;

/** Looks for the log of an invocation until CloudWatch has it. */
export class InvocationSearch {
  readonly found = new Loader<FoundInvocation>();
  #cancelNext = () => {};

  constructor(
    readonly stageId: string,
    readonly pane: Pick<Pane, "after">,
  ) {}

  /** Looks for the log of a call, as long as it may still appear. */
  async find(call: Call, mayStillAppear: () => boolean) {
    this.#cancelNext();
    const request = Service.FindInvocation(this.stageId, call);
    await this.found.load(request, true);
    if (!this.found.isCurrent(request) || this.found.error || this.found.value?.invocation || !mayStillAppear()) return;
    this.#cancelNext = this.pane.after(pause, () => this.find(call, mayStillAppear));
  }

  stop() {
    this.#cancelNext();
    this.found.cancel();
  }
}
