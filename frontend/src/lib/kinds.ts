import { Kind, type Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import { nameOf } from "./format";
import type { Route } from "./navigation.svelte";
import { t } from "./preferences.svelte";
import { resourceOf } from "./routes";

/** Says what a resource is. */
export function kindOfResource({ kind, parent }: Resource): string {
  if (kind === Kind.ECSService) return t("kind.service", { cluster: nameOf(parent) });
  switch (kind) {
    case Kind.Cluster:
      return t("kind.cluster");
    case Kind.LogGroup:
      return t("kind.logGroup");
    case Kind.TaskDefinition:
      return "Task Definition";
    case Kind.Function:
      return t("kind.function");
    case Kind.Repository:
      return t("kind.repository");
    case Kind.Instance:
      return t("kind.instance");
    case Kind.Queue:
      return t("kind.queue");
    case Kind.Parameter:
      return t("kind.parameter");
    case Kind.Topic:
      return t("kind.topic");
    case Kind.Table:
      return t("kind.table");
    case Kind.Cache:
      return t("kind.cache");
    case Kind.Database:
      return t(parent === "cluster" ? "kind.databaseCluster" : "kind.database");
    case Kind.API:
      return t("kind.api");
    case Kind.Secret:
      return "Secret";
    case Kind.Dashboard:
      return t("kind.dashboard");
    default:
      return t("kind.stateMachine");
  }
}

/** Says what a view is about, or nothing if it is a list or an overview. */
export function kindOf(route: Route): string {
  if (route.view === "execution") return t("kind.execution");
  if (route.view === "logs") return "Logs";
  if (route.view === "apiRequests") return t("requests.title");
  if (route.view === "items") return t("items.title");
  if (route.view === "parameterComparison") return t("comparison.title");
  if (route.view === "ownDashboard") return t("own.title");
  const resource = resourceOf(route);
  return resource ? kindOfResource(resource) : "";
}
