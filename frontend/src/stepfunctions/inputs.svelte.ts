import type { CancellablePromise } from "@wailsio/runtime";
import { Service, type Execution } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import { inline, readJson } from "./json";

/** Go paces the requests, more of them would only wait there. */
const parallel = 4;

/** The inputs of executions, for the search. They never change, so each one is read once. */
export class Inputs {
  /** By ARN. An input that could not be read is null. */
  #texts = $state.raw(new Map<string, string | null>());
  #queue: Execution[] = [];
  #active = new Map<string, CancellablePromise<string>>();

  constructor(
    readonly stageId: string,
    /** Is told about every input that has arrived. */
    readonly onread: (e: Execution) => void,
  ) {}

  /** The input in lower case, as the app shows JSON. */
  text(e: Execution): string | undefined {
    return this.#texts.get(e.arn) ?? undefined;
  }

  failed(e: Execution): boolean {
    return this.#texts.get(e.arn) === null;
  }

  /** Whether there is nothing to wait for. */
  settled(e: Execution): boolean {
    return this.#texts.has(e.arn);
  }

  /** Reads the inputs of these executions, and no longer those asked for before. */
  want(executions: Execution[]) {
    this.#queue = executions.filter((e) => !this.settled(e) && !this.#active.has(e.arn));
    this.#work();
  }

  forgetFailed() {
    this.#texts = new Map([...this.#texts].filter(([, text]) => text !== null));
  }

  stop() {
    this.#queue = [];
    for (const call of this.#active.values()) call.cancel();
    this.#active.clear();
  }

  #work() {
    while (this.#queue.length && this.#active.size < parallel) this.#read(this.#queue.shift()!);
  }

  #read(e: Execution) {
    const call = Service.ExecutionInput(this.stageId, e.arn);
    this.#active.set(e.arn, call);
    const store = (text: string | null) => {
      if (this.#active.get(e.arn) !== call) return; // stopped in the meantime
      this.#active.delete(e.arn);
      this.#texts = new Map(this.#texts).set(e.arn, text);
      this.#work();
      if (text !== null) this.onread(e);
    };
    call.then(
      (input) => store(inline(readJson(input)).toLowerCase()),
      () => store(null),
    );
  }
}
