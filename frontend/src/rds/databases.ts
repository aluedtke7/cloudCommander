import { Kind, Setting, type Database, type Filter, type Maintenance, type Numbers, type Pending, type Snapshot, type Storage } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/rds";
import type { Key } from "../lib/i18n";
import { percent } from "../lib/localized";
import { t } from "../lib/preferences.svelte";

type History = (number | null)[] | null | undefined;

/** An instance on its own, or a cluster with its instances. */
export type Group = { first: Database; members: Database[] };

/** Puts the instances of a cluster together with it. In the list, they follow it. */
export function groupsOf(databases: Database[] | null | undefined): Group[] {
  const groups: Group[] = [];
  for (const database of databases ?? []) {
    const last = groups.at(-1);
    if (last?.first.isCluster && database.cluster === last.first.name) last.members.push(database);
    else groups.push({ first: database, members: [] });
  }
  return groups;
}

const engines: [start: string, name: string][] = [
  ["aurora-postgresql", "Aurora PostgreSQL"],
  ["aurora", "Aurora MySQL"],
  ["postgres", "PostgreSQL"],
  ["mysql", "MySQL"],
  ["mariadb", "MariaDB"],
  ["oracle", "Oracle"],
  ["sqlserver", "SQL Server"],
  ["db2", "Db2"],
];

/** Names an engine with its version, such as "Aurora MySQL 3.08.0" for aurora-mysql 8.0.mysql_aurora.3.08.0. */
export function engineText({ engine, version }: Pick<Database, "engine" | "version">): string {
  const name = engines.find(([start]) => engine.startsWith(start))?.[1] ?? engine;
  return `${name} ${version.split("mysql_aurora.").at(-1)}`.trim();
}

export const isAurora = ({ engine }: Pick<Database, "engine">): boolean => engine.startsWith("aurora");

/** Whether the app can restart a database: an instance, unless it is in a cluster that AWS only restarts as a whole. */
export const canReboot = (database: Database): boolean => !database.isCluster && (!database.cluster || isAurora(database));

/** Whether AWS saves or restarts a database at the moment. It works as usual while RDS optimises its storage, which may take more than a day. */
export const isReady = ({ status }: Pick<Database, "status">): boolean => status === "available" || status === "storage-optimization";

/** What AWS takes as the name of a snapshot. */
export const isSnapshotName = (name: string, most: number): boolean => name.length <= most && /^[a-z]([a-z0-9]|-(?=[a-z0-9]))*$/i.test(name);

/** Whether AWS still works on a snapshot. */
export const isUnfinished = ({ status }: Pick<Snapshot, "status">): boolean => status === "creating" || status === "copying";

export const snapshotTone = (snapshot: Pick<Snapshot, "status">): "ok" | "run" | "bad" => (snapshot.status === "available" ? "ok" : isUnfinished(snapshot) || snapshot.status === "deleting" ? "run" : "bad");

const snapshotStatusKeys = ["available", "creating", "copying", "deleting", "failed"];

/** Names the status of a snapshot, with the progress if AWS tells it. */
export function snapshotText(snapshot: Pick<Snapshot, "status" | "progress">): string {
  const { status, progress } = snapshot;
  const text = snapshotStatusKeys.includes(status) ? t(`database.snapshot.status.${status}` as Key) : status;
  return isUnfinished(snapshot) && progress ? `${text} (${percent(progress)})` : text;
}

/** Finds a snapshot. AWS keeps its name in lower case. */
export const snapshotNamed = (snapshots: Snapshot[] | null | undefined, name: string): Snapshot | undefined => snapshots?.find((s) => s.name.toLowerCase() === name.toLowerCase());

/** Suggests a name with the local time, such as "orders-20270101-1432". */
export function snapshotName(database: string, at: Date, most: number): string {
  const two = (n: number) => String(n).padStart(2, "0");
  const time = `-${at.getFullYear()}${two(at.getMonth() + 1)}${two(at.getDate())}-${two(at.getHours())}${two(at.getMinutes())}`;
  return database.slice(0, most - time.length).replace(/-$/, "") + time;
}

/** CloudWatch may be this many steps behind. */
const late = 2;

/** The number of late, or nothing if the database has not reported any. */
export const latestOf = (history: History): number | undefined => (history ?? []).slice(-1 - late).findLast((n) => n !== null) ?? undefined;

/** The connections of all instances of a cluster, or nothing if none is known. */
export function connectionsOf(members: (Numbers | undefined)[]): number | undefined {
  const known = members.map((n) => latestOf(n?.connections)).filter((n) => n !== undefined);
  return known.length ? known.reduce((sum, n) => sum + n, 0) : undefined;
}

export const gigabyte = 1024 ** 3;

/** How much of the storage is free in percent, or nothing if that is not known. */
export function freeShare({ storage }: Database, room: Storage | undefined): number | undefined {
  return storage && typeof room?.free === "number" ? (100 * room.free) / (storage * gigabyte) : undefined;
}

/** Less than this is low, in percent. */
export const leastShare = 10;
const leastTime = 7 * 24 * 3_600_000;

/** Whether the storage needs attention soon. RDS may still enlarge it by itself. */
export function isLow(database: Database, room: Storage | undefined, now: number): boolean {
  if (database.status === "storage-full") return true;
  if (database.mostStorage) return false;
  const share = freeShare(database, room);
  if (share === undefined) return false;
  return share < leastShare || (!!room?.full && new Date(room.full).getTime() - now < leastTime);
}

export const isStopped = ({ status }: Database): boolean => status === "stopped";

/** Somebody has to do something about these, such as incompatible-network or restore-error. */
const isBroken = (status: string) => ["failed", "storage-full"].includes(status) || /^(incompatible|inaccessible|insufficient)-|-error$/.test(status);

/** Whether the status will change soon without anybody doing something. */
export const isBusy = ({ status }: Database): boolean => !["available", "stopped"].includes(status) && !isBroken(status);

export type Rooms = Map<string, Storage | undefined> | undefined;

function isOfKind(database: Database, kind: Kind, rooms: Rooms, now: number): boolean {
  switch (kind) {
    case Kind.KindLow:
      return isLow(database, rooms?.get(database.arn), now);
    case Kind.KindMaintenance:
      return !!database.maintenance?.length;
    default:
      return isStopped(database);
  }
}

/** Whether a group has something of a kind. */
export const hasKind = ({ first, members }: Group, kind: Kind, rooms: Rooms, now: number): boolean => [first, ...members].some((database) => isOfKind(database, kind, rooms, now));

/** The databases that the user wants to see. A cluster stays as long as one of its instances does. */
export function visibleOf(groups: Group[], { kinds, search }: Filter, rooms: Rooms, now: number): Database[] {
  const query = search.trim().toLowerCase();
  const matches = (database: Database) =>
    (!kinds?.length || kinds.some((kind) => isOfKind(database, kind, rooms, now))) && [database.name, engineText(database)].some((text) => text.toLowerCase().includes(query));
  return groups.flatMap(({ first, members }) => {
    const found = members.filter(matches);
    return found.length || matches(first) ? [first, ...found] : [];
  });
}

const statusKeys = ["available", "stopped", "stopping", "starting", "backing-up", "creating", "deleting", "modifying", "rebooting", "maintenance", "upgrading", "failed", "storage-full", "storage-optimization", "failing-over"];

/** Names a status. Rare ones stay as AWS writes them. */
export const statusText = (status: string): string => (statusKeys.includes(status) ? t(`databases.status.${status}` as Key) : status);

/** Says what is most urgent of the maintenance, or nothing. */
export function maintenanceText(maintenance: Maintenance[] | null | undefined, dateText: (date: string) => string): string {
  const earliest = (dates: (string | null)[]) => dates.filter((date) => date !== null).sort((a, b) => new Date(a).getTime() - new Date(b).getTime())[0];
  if (!maintenance?.length) return "";
  const forced = earliest(maintenance.map((m) => m.forced));
  if (forced) return t("databases.forced", { date: dateText(forced) });
  const planned = earliest(maintenance.map((m) => m.planned));
  return planned ? t("databases.planned", { date: dateText(planned) }) : t("databases.update");
}

/** Describes changes that wait, such as "class db.r6g.large, port 5433". */
export const pendingText = (pending: Pending[]): string => pending.map(({ setting, value }) => t(`database.setting.${setting}${setting === Setting.SettingStandby ? `.${value}` : ""}` as Key, { value })).join(", ");
