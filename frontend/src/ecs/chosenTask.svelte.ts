import type { Task } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";

/** The task the user looks at. It stays, although ECS soon forgets stopped tasks. */
export class ChosenTask {
  arn = $state("");
  #last: Task | undefined;

  /** Returns the task as it is in the list, or as it was when it was last there. */
  in(tasks: Task[]): Task | undefined {
    this.#last = tasks.find((t) => t.arn === this.arn) ?? (this.#last?.arn === this.arn ? this.#last : undefined);
    return this.#last;
  }
}
