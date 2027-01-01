import { beforeEach, expect, test, vi } from "vitest";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { SidebarResources } from "./sidebarResources.svelte";

const mock = vi.hoisted(() => ({ Resources: vi.fn() }));
const Kind = vi.hoisted(() => ({ StateMachine: "stateMachine", Cluster: "cluster", Function: "function", Repository: "repository", Instance: "instance", Queue: "queue", Parameter: "parameter", Secret: "secret", Topic: "topic", API: "api", Table: "table", Database: "database", Cache: "cache", Dashboard: "dashboard" }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({ Kind, Service: mock }));

const stage = (id: string, region = "eu-central-1") => ({ id, accountId: "111122223333", region, login: {} }) as Stage;
const answer = (promise: Promise<unknown>) => Object.assign(promise, { cancel: vi.fn() });
const names = (resources: SidebarResources, of: Stage) => resources.of(of, Kind.Cluster as never)?.value?.map((r) => r.name);

beforeEach(() => {
  mock.Resources.mockReset();
  mock.Resources.mockImplementation((stageId: string, kind: string) => answer(Promise.resolve([{ name: `${stageId} ${kind}` }])));
});

test("lists the resources of the stages it shows", async () => {
  const resources = new SidebarResources();
  resources.show([stage("dev")]);
  await vi.waitFor(() => expect(names(resources, stage("dev"))).toEqual(["dev cluster"]));
  resources.show([stage("dev"), stage("prod")]);
  expect(mock.Resources).toHaveBeenCalledTimes(28); // nothing twice
  resources.show([stage("prod")]);
  expect(resources.of(stage("dev"), Kind.Cluster as never)).toBeUndefined();
  expect(resources.of(stage("prod"), undefined)).toBeUndefined();
});

test("does not show the resources of another region", async () => {
  const resources = new SidebarResources();
  resources.show([stage("dev")]);
  await vi.waitFor(() => expect(names(resources, stage("dev"))).toBeDefined());
  resources.show([stage("dev", "us-east-1")]);
  expect(names(resources, stage("dev", "us-east-1"))).toBeUndefined();
  expect(mock.Resources).toHaveBeenCalledTimes(28);
});

test("keeps the names if a refresh fails", async () => {
  const resources = new SidebarResources();
  resources.show([stage("dev")]);
  await vi.waitFor(() => expect(names(resources, stage("dev"))).toBeDefined());
  mock.Resources.mockImplementation(() => answer(Promise.reject(new Error("throttled"))));
  resources.refresh();
  await vi.waitFor(() => expect(resources.of(stage("dev"), Kind.Cluster as never)?.error).toBe("throttled"));
  expect(names(resources, stage("dev"))).toEqual(["dev cluster"]);
});
