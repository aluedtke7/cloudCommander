import { beforeEach, expect, test, vi } from "vitest";
import type { Resource } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog";
import type { Stage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/stage";
import { counterpart } from "./counterpart";

const mock = vi.hoisted(() => ({ names: [] as string[], asked: [] as string[] }));
vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/catalog", () => ({
  Kind: { Parameter: "parameter" },
  Service: {
    Counterpart: async (stageId: string, resource: Resource) => {
      mock.asked.push(`${stageId} ${resource.name}`);
      return { found: mock.names.includes(resource.name), resource };
    },
  },
}));

const dev = { id: "dev", pathName: "dev" } as Stage;
const prod = { id: "prod", pathName: "prod" } as Stage;
const resource = (kind: string, name: string) => ({ kind, id: name, name, parent: "" }) as Resource;

beforeEach(() => {
  mock.names = ["/prod/db", "/dev/both", "/prod/both"];
  mock.asked = [];
});

test("prefers the same name", async () => {
  expect((await counterpart(dev, prod, resource("parameter", "/dev/both"))).resource.name).toBe("/dev/both");
  expect(mock.asked).toEqual(["prod /dev/both"]);
});

test("finds a parameter whose name contains the stage", async () => {
  expect(await counterpart(dev, prod, resource("parameter", "/dev/db"))).toEqual({ found: true, resource: resource("parameter", "/prod/db") });
});

test("translates only the names of parameters", async () => {
  expect((await counterpart(dev, prod, resource("logGroup", "/dev/db"))).found).toBe(false);
  expect(mock.asked).toEqual(["prod /dev/db"]);
});
