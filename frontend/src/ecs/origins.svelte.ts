import { Service, type Origin } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stepfunctions";
import type { Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";
import { Loader } from "../lib/loader.svelte";

/** Which executions started the tasks of a list, as far as the app has seen them. */
export class Origins {
  #known = new Loader<{ [task: string]: Origin | undefined } | null>();

  constructor(readonly stageId: string) {}

  of(task: Task): Origin | undefined {
    return this.#known.value?.[task.arn];
  }

  /** Looks up the tasks that do not belong to a service. */
  update(tasks: Task[]) {
    const single = tasks.filter((t) => !t.service).map((t) => t.arn);
    if (single.length) this.#known.load(Service.Origins(this.stageId, single), true);
  }

  /** Adds what a search has found. */
  remember(task: Task, origin: Origin) {
    this.#known.value = { ...this.#known.value, [task.arn]: origin };
  }

  stop() {
    this.#known.cancel();
  }
}
