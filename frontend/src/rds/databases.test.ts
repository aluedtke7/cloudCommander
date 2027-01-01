import { expect, test, vi } from "vitest";
import type { Database, Maintenance, Numbers, Pending, Snapshot, Storage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
import { canReboot, connectionsOf, engineText, freeShare, gigabyte, groupsOf, hasKind, isBusy, isLow, isReady, isSnapshotName, latestOf, maintenanceText, pendingText, snapshotName, snapshotNamed, snapshotText, snapshotTone, statusText, visibleOf } from "./databases";

vi.mock("../../bindings/github.com/aluedtke7/cloudCommander/internal/rds", () => ({ Kind: { KindLow: "low", KindMaintenance: "maintenance", KindStopped: "stopped" }, Setting: { SettingStandby: "standby" } }));
vi.mock("../lib/preferences.svelte", () => ({ t: (key: string, values?: Record<string, string>) => [key, ...Object.values(values ?? {})].join(" ") }));
vi.mock("../lib/localized", () => ({ percent: (n: number) => `${n} %` }));

const now = new Date("2027-01-01T12:00:00Z").getTime();
const database = (name: string, rest: Partial<Database> = {}) =>
  ({ arn: `arn:${name}`, name, isCluster: false, cluster: "", engine: "postgres", version: "16.4", status: "available", storage: 100, mostStorage: 0, maintenance: [], ...rest }) as Database;
const room = (free: number, full: string | null = null) => ({ free: free * gigabyte, full, history: [], start: "", step: 3600 }) as Storage;
const due = (rest: Partial<Maintenance> = {}): Maintenance => ({ action: "system-update", description: "", planned: null, forced: null, ...rest });

const all = [
  database("inventory"),
  database("orders", { isCluster: true, engine: "aurora-postgresql", storage: 0, maintenance: [due()] }),
  database("orders-1", { cluster: "orders", engine: "aurora-postgresql", storage: 0 }),
  database("orders-2", { cluster: "orders", engine: "aurora-postgresql", storage: 0, maintenance: [due()] }),
  database("lonely", { cluster: "unknown" }),
  database("archive", { status: "stopped", engine: "mysql" }),
];
const groups = groupsOf(all);
const rooms = new Map([["arn:inventory", room(5)]]);
const names = (kinds: string[], search = "") => visibleOf(groups, { kinds: kinds as never, search }, rooms, now).map((d) => d.name);

test("puts instances together with their cluster", () => {
  expect(groups.map(({ first, members }) => [first.name, ...members.map((m) => m.name)])).toEqual([["inventory"], ["orders", "orders-1", "orders-2"], ["lonely"], ["archive"]]);
  expect(groupsOf(null)).toEqual([]);
});

test("filters, and keeps the cluster of an instance", () => {
  expect(names([])).toHaveLength(6);
  expect(names(["low"])).toEqual(["inventory"]);
  expect(names(["maintenance"])).toEqual(["orders", "orders-2"]);
  expect(names(["low", "stopped"])).toEqual(["inventory", "archive"]);
  expect(names([], "ORDERS-1")).toEqual(["orders", "orders-1"]);
  expect(names([], "mysql")).toEqual(["archive"]);
  expect(groups.filter((group) => hasKind(group, "maintenance" as never, rooms, now))).toHaveLength(1);
});

test("knows when the storage is low", () => {
  const plain = database("a");
  expect(freeShare(plain, room(25))).toBe(25);
  expect(freeShare(database("a", { storage: 0 }), room(25))).toBeUndefined();
  expect(freeShare(plain, { ...room(1), free: null })).toBeUndefined();
  expect(freeShare(plain, room(0))).toBe(0);
  expect([isLow(plain, room(9), now), isLow(plain, room(10), now), isLow(plain, room(0), now), isLow(plain, undefined, now)]).toEqual([true, false, true, false]);
  expect([isLow(plain, room(50, "2027-01-05T12:00:00Z"), now), isLow(plain, room(50, "2027-02-05T12:00:00Z"), now)]).toEqual([true, false]);
  expect(isLow(database("a", { mostStorage: 500 }), room(5, "2027-01-02T12:00:00Z"), now)).toBe(false);
  expect(isLow(database("a", { mostStorage: 500, status: "storage-full" }), undefined, now)).toBe(true);
});

test("names engines and statuses", () => {
  expect([all[0], all[1], { engine: "aurora-mysql", version: "8.0.mysql_aurora.3.08.0" }, { engine: "sqlserver-ex", version: "15.00" }, { engine: "custom", version: "" }].map(engineText)).toEqual(["PostgreSQL 16.4", "Aurora PostgreSQL 16.4", "Aurora MySQL 3.08.0", "SQL Server 15.00", "custom"]);
  expect([statusText("available"), statusText("configuring-log-exports")]).toEqual(["databases.status.available", "configuring-log-exports"]);
  expect(["available", "stopped", "failed", "inaccessible-encryption-credentials", "rebooting"].map((status) => isBusy(database("a", { status })))).toEqual([false, false, false, false, true]);
});

test("only takes numbers of late", () => {
  expect(latestOf([1, 2, null, null])).toBe(2);
  expect(latestOf([1, null, null, null])).toBeUndefined();
  expect(latestOf([5, 0])).toBe(0);
  expect(latestOf(null)).toBeUndefined();
  const n = (connections: (number | null)[]) => ({ cpu: null, connections }) as Numbers;
  expect([connectionsOf([n([3]), undefined, n([4])]), connectionsOf([undefined])]).toEqual([7, undefined]);
});

test("says what is most urgent", () => {
  const date = (at: string) => at.slice(0, 10);
  expect(maintenanceText([], date)).toBe("");
  expect(maintenanceText([due()], date)).toBe("databases.update");
  expect(maintenanceText([due({ planned: "2027-01-03" }), due({ planned: "2027-01-02" })], date)).toBe("databases.planned 2027-01-02");
  expect(maintenanceText([due({ planned: "2027-01-03" }), due({ forced: "2027-01-12" })], date)).toBe("databases.forced 2027-01-12");
  expect(pendingText([{ setting: "class", value: "db.r6g.large" }, { setting: "standby", value: "true" }, { setting: "password", value: "" }] as Pending[])).toBe("database.setting.class db.r6g.large, database.setting.standby.true true, database.setting.password ");
});

test("only restarts what AWS restarts on its own", () => {
  expect([all[0], all[1], all[2], all[4]].map(canReboot)).toEqual([true, false, true, false]);
});

test("lets the user act while RDS optimises the storage", () => {
  expect(["available", "storage-optimization", "rebooting", "stopped"].map((status) => isReady({ status }))).toEqual([true, true, false, false]);
});

test("suggests and checks the name of a snapshot", () => {
  const at = new Date(2027, 0, 1, 9, 5);
  expect(snapshotName("orders", at, 63)).toBe("orders-20270101-0905");
  const long = snapshotName(`${"a".repeat(48)}-${"b".repeat(14)}`, at, 63);
  expect([long, isSnapshotName(long, 63)]).toEqual([`${"a".repeat(48)}-20270101-0905`, true]);
  expect(["a", "Before-Update-2", "", "2nd", "a-", "a--b", "a_b", "a b", "ä"].map((name) => isSnapshotName(name, 63))).toEqual([true, true, false, false, false, false, false, false, false]);
  expect(isSnapshotName("a".repeat(64), 63)).toBe(false);
});

test("tells how far a snapshot is", () => {
  const texts = [["creating", 45], ["creating", 0], ["available", 100], ["failed", 10], ["incompatible-restore", 0]].map(([status, progress]) => snapshotText({ status, progress } as Snapshot));
  expect(texts).toEqual(["database.snapshot.status.creating (45 %)", "database.snapshot.status.creating", "database.snapshot.status.available", "database.snapshot.status.failed", "incompatible-restore"]);
  expect(["creating", "copying", "deleting", "available", "failed"].map((status) => snapshotTone({ status }))).toEqual(["run", "run", "run", "ok", "bad"]);
  const all = [{ name: "before-update" }] as Snapshot[];
  expect([snapshotNamed(all, "Before-Update"), snapshotNamed(all, "before"), snapshotNamed(null, "x")]).toEqual([all[0], undefined, undefined]);
});
