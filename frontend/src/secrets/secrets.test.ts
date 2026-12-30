import { expect, test, vi } from "vitest";
import type { Details, Secret, Version } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager";
import { daysAgo, fieldsOf, matches, rotationProblem, withFields } from "./secrets";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/secretsmanager", () => ({
  Kind: { KindOverdue: "overdue", KindUnrotated: "unrotated", KindUnused: "unused", KindDeleted: "deleted" },
}));

const now = Date.parse("2026-12-30T12:00:00Z");
type Changes = Partial<Omit<Secret, "rotation">> & { rotation?: Partial<Secret["rotation"]> };
const secret = (name: string, { rotation, ...more }: Changes = {}) =>
  ({ name, created: "2026-12-01T00:00:00Z", accessed: "2026-12-30T00:00:00Z", deleted: null, rotation: { enabled: false, next: null, ...rotation }, ...more }) as Secret;

const all = [
  secret("Billing/db", { rotation: { enabled: true, next: "2026-12-25T00:00:00Z" } }),
  secret("orders/db", { rotation: { enabled: true, next: "2027-01-18T00:00:00Z" } }),
  secret("off", { rotation: { enabled: false, next: "2026-12-25T00:00:00Z" } }),
  secret("legacy", { accessed: "2026-10-01T00:00:00Z" }),
  secret("never", { accessed: null, created: "2025-01-01T00:00:00Z" }),
  secret("going", { deleted: "2026-12-20T00:00:00Z", rotation: { enabled: true, next: "2026-12-25T00:00:00Z" } }),
];
const found = (kinds: string[], search = "") => all.filter((s) => matches(s, { kinds: kinds as never, search }, now)).map((s) => s.name);

test("filters secrets", () => {
  expect(found([])).toHaveLength(6);
  expect(found(["overdue"])).toEqual(["Billing/db"]);
  expect(found(["unrotated"])).toEqual(["off", "legacy", "never"]);
  expect(found(["unused"])).toEqual(["legacy", "never"]);
  expect(found(["deleted"])).toEqual(["going"]);
  expect(found(["overdue", "deleted"])).toEqual(["Billing/db", "going"]);
  expect(found([], " DB")).toEqual(["Billing/db", "orders/db"]);
});

test("counts days as AWS does", () => {
  expect([daysAgo("2026-12-30T00:00:00Z", now), daysAgo("2026-12-29T00:00:00Z", now), daysAgo("2026-12-31T00:00:00Z", now)]).toEqual([0, 1, 0]);
});

test("tells how the rotation is doing", () => {
  const version = (created: string | null, unfinished = true) => ({ id: "v", stages: [], unfinished, created, accessed: null }) as Version;
  const problem = (s: Secret, ...versions: Version[]) => rotationProblem({ secret: s, versions } as unknown as Details, now);
  const [overdue, fine, , , , deleted] = all;
  expect(problem(fine, version("2026-12-19T00:00:00Z", false))).toBeUndefined();
  expect(problem(overdue)).toBe("overdue");
  expect(problem(overdue, version("2026-12-25T00:00:00Z"))).toBe("stuck");
  expect(problem(fine, version("2026-12-30T11:55:00Z"))).toBe("running");
  expect(problem(fine, version(null))).toBe("stuck");
  expect(problem(deleted, version("2026-12-25T00:00:00Z"))).toBeUndefined();
});

test("shows only fields without being asked that are harmless", () => {
  expect(fieldsOf('{"username":"app","Password":"p","port":5432,"id":12345678901234567890,"nested":{"a":1}}')).toEqual([
    { name: "username", value: "app", harmless: true },
    { name: "Password", value: "p", harmless: false },
    { name: "port", value: "5432", harmless: true },
    { name: "id", value: "12345678901234567890", harmless: false },
    { name: "nested", value: '{ "a": 1 }', harmless: false },
  ]);
});

test("a harmless name does not uncover what is nested below it", () => {
  const harmless = fieldsOf('{"database":{"host":"h","password":"p"},"host":["h","p"],"user":{},"port":5432,"engine":null}')!.map((f) => f.harmless);
  expect(harmless).toEqual([false, false, false, true, true]);
});

test("leaves other secrets as they are", () => {
  expect(["plain", "[1]", "{}", '"text"', "42", ""].map(fieldsOf)).toEqual(Array(6).fill(undefined));
});

test("changes single fields and keeps the others", () => {
  const text = '{"username":"app", "password":"old\\r\\nkey", "port":5432, "id":12345678901234567890}';
  expect(withFields(text, {})).toBe(text);
  expect(withFields(text, { username: "app", password: "" })).toBe(text); // left empty
  const changed = withFields(text, { password: "a\n\"b\"", port: "5433", username: "" })!;
  expect(JSON.parse(changed)).toMatchObject({ username: "", password: 'a\r\n"b"', port: 5433 });
  expect(Object.keys(JSON.parse(changed))).toEqual(["username", "password", "port", "id"]);
  expect(changed).toContain("12345678901234567890");
  expect(withFields(text, { port: "a port" })).toBeUndefined();
  expect(withFields("plain", {})).toBeUndefined();
});

test("leaves everything as it is that belongs to other fields", () => {
  const text = '{ "a": {"b": [1.0, "}"], "password": "x"},\n  "rate": 0.12345678901234567890, "password": "old", "password" : "p\\"}" , "n":1e400}';
  expect(withFields(text, { password: "new" })).toBe(text.replace('"p\\"}"', '"new"'));
  expect(withFields(text, { a: "[2]", n: " 7.0 " })).toBe(text.replace('{"b": [1.0, "}"], "password": "x"}', "[2]").replace("1e400", "7.0"));
});
