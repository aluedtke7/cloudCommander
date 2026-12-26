import { ExecutionStatus } from "../../bindings/github.com/aws/aws-sdk-go-v2/service/sfn/types";

/** AWS may tell the old state of an execution for this long after something has changed. */
const settlingTime = 15_000;
const quick = 2_000;
const usual = 10_000;

/** Says when to read an execution again. */
export class Settling {
  #until: number;

  /** An execution may have been started just now, so that AWS does not know it yet. */
  constructor(readonly now: () => number = Date.now) {
    this.#until = now() + settlingTime;
  }

  /** The user has changed the execution. */
  begin() {
    this.#until = this.now() + settlingTime;
  }

  get #settling(): boolean {
    return this.now() < this.#until;
  }

  /** Returns how many milliseconds to wait after an answer, or nothing if the execution has ended. */
  pause(status: ExecutionStatus, changed: boolean): number | undefined {
    if (changed && this.#settling) return quick;
    return status === ExecutionStatus.ExecutionStatusRunning ? usual : undefined;
  }

  /** Returns how many milliseconds to wait after an error, or nothing if it is a real one. */
  pauseAfter(error: string): number | undefined {
    return this.#settling && error.includes("ExecutionDoesNotExist") ? quick : undefined;
  }
}
