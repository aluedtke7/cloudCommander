import type { CancellablePromise } from "@wailsio/runtime";
import type { LogSource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
import { Service, type Invocation, type InvocationLog } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/lambda";
import { errorText } from "../lib/format";
import { clean, level, type LogLine } from "../logs/lines";
import type { LogReader } from "../logs/logLines.svelte";

/** What Lambda logs about a timeout, and the Go library about an error. They name no level. */
const failure = / Task timed out after |^[\d/:. ]*\{"errorMessage":"/;

/** The lines of an invocation. It has ended, so there will be no new ones. */
export class InvocationLines implements LogReader {
  lines = $state.raw<LogLine[]>([]);
  error = $state("");
  loading = $state(true);
  trimmed = $state(false);
  readonly sources: LogSource[] = [];
  readonly readable: LogSource[] = [];
  readonly followed: number[] = [];
  readonly live = true;
  readonly following = false;
  readonly loadingOlder = false;
  /** The stream has other invocations too. */
  readonly savable = false;
  #call: CancellablePromise<InvocationLog> | undefined;

  constructor(
    readonly stageId: string,
    readonly group: string,
    readonly invocation: Invocation,
  ) {}

  async start() {
    this.loading = true;
    this.error = "";
    const call = Service.InvocationLog(this.stageId, this.group, this.invocation);
    this.#call = call;
    try {
      const log = await call;
      if (this.#call !== call) return;
      this.trimmed = log.trimmed;
      this.lines = (log.lines ?? []).map((l, id) => {
        const message = clean(l.message);
        return { id, time: new Date(l.time).getTime(), message, source: 0, level: failure.test(message) ? "error" : level(message) };
      });
    } catch (e) {
      if (this.#call !== call) return;
      this.error = errorText(e);
    }
    this.loading = false;
  }

  stop() {
    this.#call?.cancel();
    this.#call = undefined;
  }

  retry() {
    this.stop();
    this.start();
  }

  hasOlder(): boolean {
    return false;
  }

  async loadOlder() {}
  setLive() {}
}
