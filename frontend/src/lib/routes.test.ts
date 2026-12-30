import { expect, test, vi } from "vitest";
import type { Route } from "./navigation.svelte";
import { sameResource } from "./routes";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({
  Kind: { TaskDefinition: "taskDefinition", Dashboard: "dashboard" },
}));

const definition: Route = { stageId: "prod", view: "taskDefinition", family: "shop-api" };

test("tells resources of the same name apart", () => {
  expect(sameResource(definition, { ...definition })).toBe(true);
  expect(sameResource(definition, { stageId: "prod", view: "dashboard", dashboard: "shop-api" })).toBe(false);
  expect(sameResource(definition, { ...definition, stageId: "dev" })).toBe(false);
  expect(sameResource(definition, undefined)).toBe(false);
  expect(sameResource({ stageId: "prod", view: "clusters" }, { stageId: "prod", view: "clusters" })).toBe(false);
});
