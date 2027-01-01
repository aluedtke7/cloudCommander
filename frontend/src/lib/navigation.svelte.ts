import { visited } from "./visited.svelte";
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

/** What a view shows. */
export type Route = { stageId: string } & (
  | { view: "stage" | "stateMachines" | "clusters" | "taskDefinitions" | "functions" | "repositories" | "instances" | "topics" | "apis" | "tables" | "databases" | "caches" | "queues" | "parameters" | "secrets" | "dashboards" | "logGroups" }
  | { view: "executions"; stateMachine: string }
  /**
   * With data, it shows what went into that step and what came out; "" stands for the whole execution.
   * With step, it begins with that step, and with the log of an invocation if that has a number.
   */
  | { view: "execution"; execution: string; data?: string; step?: string; invocation?: number }
  | { view: "cluster"; cluster: string }
  | { view: "service"; cluster: string; service: string }
  /** Compares the revisions a service has used, latest first. */
  | { view: "revisions"; cluster: string; service: string; deployed: string[] }
  /** A task definition by its name, without a revision. With json, it shows that revision as JSON; "" stands for the latest one. */
  | { view: "taskDefinition"; family: string; json?: string }
  /** Compares a revision, given as family:revision, with others of the same task definition. */
  | { view: "definitionRevisions"; family: string; revision: string }
  | { view: "function"; function: string }
  /** By its ARN. */
  | { view: "repository"; repository: string }
  /** By its ID. The name is the one it has in the list. */
  | { view: "instance"; instance: string; name: string }
  /** By its URL. */
  | { view: "queue"; queue: string }
  /** By its ARN. */
  | { view: "topic"; topic: string }
  /** By its ID. The kind is REST, HTTP or WEBSOCKET. Without one of its own stages, the view chooses one. */
  | { view: "api"; api: string; kind: string; name: string; apiStage?: string }
  /** A table of DynamoDB, by its name. */
  | { view: "table"; table: string }
  /** An instance or a cluster of RDS, by its ARN. */
  | { view: "database"; database: string }
  /** A cache of ElastiCache, by its ARN. */
  | { view: "cache"; cache: string }
  /** Finds items of a table. */
  | { view: "items"; table: string }
  /** The calls of an API stage, from its access log. */
  | { view: "apiRequests"; api: string; kind: string; name: string; apiStage: string }
  /** By its name. */
  | { view: "parameter"; parameter: string }
  /** Compares the parameters in a folder with those of another stage. */
  | { view: "parameterComparison"; folder: string; other: string }
  /** By its ARN. */
  | { view: "secret"; secret: string }
  /** A dashboard of CloudWatch, by its name. */
  | { view: "dashboard"; dashboard: string }
  /** A dashboard of the user, by its ID. It belongs to no stage, so stageId is empty. */
  | { view: "ownDashboard"; dashboard: string }
  | { view: "logs"; target: LogTarget }
  /** Without a stream, it shows the latest one. */
  | { view: "logGroup"; group: string; stream?: string }
);

/** The places the user has been to, like in a browser. */
export class Navigation {
  #routes = $state.raw<Route[]>([]);
  #index = $state(-1);

  readonly current = $derived<Route | undefined>(this.#routes[this.#index]);
  readonly canGoBack = $derived(this.#index > 0);
  readonly canGoForward = $derived(this.#index < this.#routes.length - 1);

  constructor(
    route: Route | undefined,
    /** Shows a route in a tab of its own. */
    readonly openTab: (route: Route) => void,
  ) {
    if (route) this.#show(route);
  }

  /** Shows a route here, or in a new tab if the user holds ⌘ or Ctrl during the click. */
  go(route: Route) {
    if (asksForTab(window.event)) this.openTab(route);
    else this.#show(route);
  }

  /** Shows a route in place of the current one, which is no longer on the way back. */
  replace(route: Route) {
    visited.add(route);
    this.#routes = this.#routes.with(this.#index, route);
  }

  #show(route: Route) {
    visited.add(route);
    if (JSON.stringify(route) === JSON.stringify(this.#routes[this.#index])) return;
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

/** Whether the user holds ⌘ or Ctrl during a click. On macOS, Ctrl with a click opens the context menu instead. */
export function asksForTab(event: Event | undefined): boolean {
  return !!event && "metaKey" in event && event.type.includes("click") && (!!event.metaKey || !!(event as MouseEvent).ctrlKey);
}
