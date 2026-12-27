import { Service, type Answer } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { errorText } from "../lib/format";

/** The last invocation of a function that the user has made here. It goes on while another view is shown. */
export class FunctionCall {
  /** The event, so that the user can use it again. It may hold secrets, so it is not saved. */
  event = $state("{}");
  /** When the function was invoked, or undefined if there is nothing to show. */
  started = $state.raw<Date>();
  running = $state(false);
  answer = $state.raw<Answer>();
  error = $state("");

  constructor(
    readonly stageId: string,
    readonly name: string,
  ) {}

  /** Invokes the function. It returns when that has begun, and fails if it is not allowed. */
  async start(event: string, typed: string) {
    const id = await Service.Invoke(this.stageId, this.name, event, typed);
    this.event = event;
    this.started = new Date();
    this.answer = undefined;
    this.error = "";
    this.running = true;
    this.#wait(id);
  }

  async #wait(id: string) {
    try {
      let answer: Answer | null = null;
      while (!answer) answer = await Service.Answer(id);
      this.answer = answer;
    } catch (e) {
      this.error = errorText(e);
    }
    this.running = false;
  }

  /** Forgets the answer. */
  close() {
    this.started = undefined;
    this.answer = undefined;
    this.error = "";
  }
}

const calls = new Map<string, FunctionCall>();

export function callOf(stageId: string, name: string): FunctionCall {
  const key = `${stageId}|${name}`;
  const call = calls.get(key) ?? new FunctionCall(stageId, name);
  calls.set(key, call);
  return call;
}
