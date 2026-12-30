import { expect, test } from "vitest";
import type { Parameter } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/parameters";
import { compareFolders } from "./comparison";
import { mappedName } from "./names";

const parameter = (name: string, value: string | null, type = "String") => ({ name, value, type, secret: type === "SecureString", number: 1 }) as Parameter;
const dev = { pathName: "dev" };
const prod = { pathName: "prod" };
const plain = { pathName: undefined };
const compare = (folder: string, a: Parameter[], b: Parameter[], stages: [{ pathName?: string }, { pathName?: string }] = [dev, prod]) => {
  const { folders, pairs } = compareFolders(folder, { stage: stages[0], parameters: a }, { stage: stages[1], parameters: b });
  return { folders, pairs: pairs.map((p) => `${p.label} ${p.sides.map((s) => s?.name ?? "-").join(" ")} ${p.result}`) };
};

test("translates the name of the stage in a path", () => {
  expect(mappedName("/dev/orders/db", dev, prod)).toBe("/prod/orders/db");
  expect(mappedName("/orders/dev/db", dev, prod)).toBe("/orders/prod/db");
  expect(mappedName("/orders-dev/device", dev, prod)).toBeUndefined();
  expect(mappedName("/dev/orders", dev, plain)).toBeUndefined();
  expect(mappedName("/dev/orders", plain, prod)).toBeUndefined();
});

test("compares parameters of the same name", () => {
  const a = [parameter("/orders/a", "1"), parameter("/orders/b", "1"), parameter("/orders/c", "1"), parameter("/orders-old/x", "1")];
  const b = [parameter("/orders/a", "1"), parameter("/orders/b", "2"), parameter("/orders/d", "1"), parameter("/other/a", "1")];
  expect(compare("/orders", a, b, [plain, plain])).toEqual({
    folders: ["/orders", "/orders"],
    pairs: ["a /orders/a /orders/a same", "b /orders/b /orders/b different", "c /orders/c - missing", "d - /orders/d missing"],
  });
});

test("finds the folder of the other stage", () => {
  const a = [parameter("/dev/orders/a", "1"), parameter("/dev/orders/b", "1")];
  const b = [parameter("/prod/orders/a", "1"), parameter("/prod/orders/c", "1")];
  expect(compare("/dev/orders", a, b)).toEqual({
    folders: ["/dev/orders", "/prod/orders"],
    pairs: ["a /dev/orders/a /prod/orders/a same", "b /dev/orders/b - missing", "c - /prod/orders/c missing"],
  });
  expect(compare("/prod/orders", b, a, [prod, dev]).folders).toEqual(["/prod/orders", "/dev/orders"]);
});

test("prefers the same name to a translated one", () => {
  const a = [parameter("/orders/dev/a", "1"), parameter("/orders/prod/a", "2"), parameter("/orders/dev/b", "3")];
  const b = [parameter("/orders/prod/a", "2"), parameter("/orders/prod/b", "3")];
  expect(compare("/orders", a, b).pairs).toEqual([
    "dev/a /orders/dev/a - missing",
    "dev/b /orders/dev/b /orders/prod/b same",
    "prod/a /orders/prod/a /orders/prod/a same",
  ]);
});

test("a forgotten parameter does not hide the folder of the other stage", () => {
  const a = [parameter("/dev/a", "1"), parameter("/dev/both", "1")];
  const b = [parameter("/dev/test", "1"), parameter("/dev/both", "1"), parameter("/prod/a", "1"), parameter("/prod/both", "2")];
  expect(compare("/dev", a, b)).toEqual({
    folders: ["/dev", "/prod"],
    pairs: ["a /dev/a /prod/a same", "both /dev/both /dev/both same", "both - /prod/both missing", "test - /dev/test missing"],
  });
});

test("does not claim to know secret or unreadable values", () => {
  const a = [parameter("/o/key", null, "SecureString"), parameter("/o/open", null, "SecureString"), parameter("/o/denied", null)];
  const b = [parameter("/o/key", null, "SecureString"), parameter("/o/open", "1"), parameter("/o/denied", "1")];
  expect(compare("/o", a, b).pairs.map((p) => p.split(" ").at(-1))).toEqual(["unreadable", "secret", "different"]);
});
