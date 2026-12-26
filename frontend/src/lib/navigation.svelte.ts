import type { TaskRef } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ecs";

/** Whose logs to show. */
export type LogTarget = {
  /** Where the logs come from, from the outside in, such as execution, step and task. */
  path: string[];
  tasks: TaskRef[];
  /** The ARN of the execution that started the tasks, if known. */
  execution?: string;
  /** When the last task ended, if none is running. */
  ended?: string;
  /** The ARN of the state machine that started them, which remembers the chosen container. */
  stateMachine?: string;
};

/** What the main window shows. */
export type Route = { stageId: string } & (
  | { view: "stage" | "stateMachines" | "clusters" }
  | { view: "executions"; stateMachine: string }
  /** With data, it shows what went into that step and what came out; "" stands for the whole execution. */
  | { view: "execution"; execution: string; data?: string }
  | { view: "cluster"; cluster: string }
  | { view: "service"; cluster: string; service: string }
  /** Compares the revisions a service has used, latest first. */
  | { view: "revisions"; cluster: string; service: string; deployed: string[] }
  | { view: "logs"; target: LogTarget }
);

/** The AWS service a view belongs to. Logs are reached from both. */
export function serviceOf(view: Route["view"] | undefined): "stepfunctions" | "ecs" | undefined {
  switch (view) {
    case "stateMachines":
    case "executions":
    case "execution":
      return "stepfunctions";
    case "clusters":
    case "cluster":
    case "service":
    case "revisions":
      return "ecs";
  }
  return undefined;
}

/** The places the user has been to, like in a browser. */
class Navigation {
  #routes = $state.raw<Route[]>([]);
  #index = $state(-1);

  readonly current = $derived<Route | undefined>(this.#routes[this.#index]);
  readonly canGoBack = $derived(this.#index > 0);
  readonly canGoForward = $derived(this.#index < this.#routes.length - 1);

  go(route: Route) {
    if (JSON.stringify(route) === JSON.stringify(this.current)) return;
    this.#routes = [...this.#routes.slice(0, this.#index + 1), route].slice(-50);
    this.#index = this.#routes.length - 1;
  }

  back() {
    if (this.canGoBack) this.#index--;
  }

  forward() {
    if (this.canGoForward) this.#index++;
  }
}

export const navigation = new Navigation();
