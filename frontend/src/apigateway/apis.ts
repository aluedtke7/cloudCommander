import { Choice, Kind, TargetKind, type Deployment, type Filter, type Numbers, type Request, type Route as ApiRoute, type RouteNumbers, type Stage as ApiStage, type StageName } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/apigateway";
import { totalOf } from "../lib/history";

// A stage of API Gateway is no stage of the app. Here, it is always called an API stage.

/** What identifies an API stage in a list. */
export const keyOf = ({ id, stage }: Pick<ApiStage, "id" | "stage">): string => `${id}|${stage}`;

export const stageNameOf = ({ id, name, kind, stage }: ApiStage): StageName => ({ id, name, kind, stage });

const kindNames: Record<string, string> = { [Kind.REST]: "REST", [Kind.HTTP]: "HTTP", [Kind.WebSocket]: "WebSocket" };
export const kindName = (kind: string): string => kindNames[kind] ?? kind;

const kindsOf = { [Choice.ChoiceREST]: Kind.REST, [Choice.ChoiceHTTP]: Kind.HTTP, [Choice.ChoiceWebSocket]: Kind.WebSocket } as Record<Choice, Kind>;

export function isOfChoice(stage: ApiStage, choice: Choice, numbers: Numbers | undefined): boolean {
  return choice === Choice.ChoiceFailed ? totalOf(numbers?.serverErrors) > 0 : stage.kind === kindsOf[choice];
}

/** Whether an API stage is one of those the user wants to see. Failures narrow down the kinds, which add up. */
export function matches(stage: ApiStage, { kinds, search }: Pick<Filter, "kinds" | "search">, numbers: Numbers | undefined): boolean {
  const wanted = kinds ?? [];
  if (wanted.includes(Choice.ChoiceFailed) && !isOfChoice(stage, Choice.ChoiceFailed, numbers)) return false;
  const types = wanted.filter((choice) => choice !== Choice.ChoiceFailed);
  if (types.length && !types.some((choice) => isOfChoice(stage, choice, numbers))) return false;
  const query = search.trim().toLowerCase();
  // The addresses of AWS only differ in the ID of the API. What the user has pasted may be one.
  return query.includes(`${stage.id.toLowerCase()}.execute-api.`) || [stage.name, stage.stage, stage.id, ...(stage.addresses ?? [])].some((text) => text.toLowerCase().includes(query));
}

export const isOlder = (a: Pick<Deployment, "created">, b: Pick<Deployment, "created">): boolean => new Date(a.created) < new Date(b.created);

/** Which of other deployments the user most likely wants: the one before the current one, or else the latest. They are listed newest first. */
export const likelyTarget = (others: Deployment[], current: Deployment): Deployment | undefined => others.find((d) => isOlder(d, current)) ?? others[0];

/** A route with its numbers, if CloudWatch has any. */
export type Row = { route: ApiRoute; numbers?: RouteNumbers };

export const routeKey = ({ method, path }: Pick<ApiRoute, "method" | "path">): string => (method ? `${method} ${path}` : path);

/** Whether a route only answers the question of browsers what they may do. API Gateway adds one for every path. */
export const isPreflight = ({ method, target }: ApiRoute): boolean => method === "OPTIONS" && target?.kind === TargetKind.TargetMock;

/** Puts the routes that fail most first. The others keep their order. */
export function sortRows(rows: Row[]): Row[] {
  return rows.toSorted((a, b) => (b.numbers?.serverErrors ?? 0) - (a.numbers?.serverErrors ?? 0));
}

/** How callers sign in, with how many routes ask for it. The most common way comes first. */
export function authorizationsOf(routes: ApiRoute[]): { authorization: string; authorizer: string; count: number }[] {
  const found = new Map<string, { authorization: string; authorizer: string; count: number }>();
  for (const { authorization, authorizer } of routes) {
    const key = `${authorization}|${authorizer}`;
    const entry = found.get(key) ?? { authorization, authorizer, count: 0 };
    entry.count++;
    found.set(key, entry);
  }
  return [...found.values()].sort((a, b) => b.count - a.count);
}

/** Returns the route that has answered a call. A route for ANY method has all those without one of their own. */
export function routeOfRequest({ method, path }: Pick<Request, "method" | "path">, routes: ApiRoute[]): ApiRoute | undefined {
  const at = (wanted: string) => routes.find((r) => r.path === path && r.method === wanted);
  return path ? (at(method) ?? at("ANY")) : undefined;
}

/** When API Gateway answered a call, as far as the access log tells. */
export function answeredAt({ started, logged, latency }: Pick<Request, "started" | "logged" | "latency">): string {
  return latency === null ? logged : new Date(new Date(started).getTime() + latency).toISOString();
}
