import { CheckState, Kind, type Check, type Details, type Filter, type Instance, type Volume } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/ec2";
import { clean, level, type Level } from "../logs/lines";

/** Whether an instance is one of a kind. */
export function isOfKind({ state, checks }: Instance, kind: Kind): boolean {
  if (kind === Kind.KindImpaired) return !!checks?.some((c) => c.state === CheckState.CheckFailed);
  return state === (kind === Kind.KindRunning ? "running" : "stopped");
}

/** Whether an instance is one of those the user wants to see. */
export function matches(instance: Instance, { kinds, search }: Filter): boolean {
  if (kinds?.length && !kinds.some((kind) => isOfKind(instance, kind))) return false;
  const query = search.trim().toLowerCase();
  const { id, name, privateIp, publicIp, group, tags } = instance;
  return [id, name, privateIp, publicIp, group, ...(tags ?? []).map((tag) => `${tag.key}=${tag.value}`)].some((text) => text.toLowerCase().includes(query));
}

/** Whether something will change soon, so that it is worth looking again. */
export function isChanging({ state, checks }: Instance): boolean {
  return ["pending", "stopping", "shutting-down"].includes(state) || !!checks?.some((c) => c.state === CheckState.CheckStarting);
}

/** Sums up checks in the worst state one of them has, or returns nothing without checks. */
export function summary(checks: Check[] | null): { state: CheckState; passed: number; total: number } | undefined {
  if (!checks?.length) return undefined;
  const worst = [CheckState.CheckFailed, CheckState.CheckStarting, CheckState.CheckUnknown].find((state) => checks.some((c) => c.state === state));
  return { state: worst ?? CheckState.CheckPassed, passed: checks.filter((c) => c.state === CheckState.CheckPassed).length, total: checks.length };
}

/** What the user types to change an instance, as confirmation in actions.go. */
export const confirmationOf = ({ id, name }: Instance): string => name || id.slice(-8);

/** What the user should know before an instance stops, as keys of texts. */
export function stopWarnings({ instance, hardware, volumes }: Details) {
  const warnings: ("halt.group" | "halt.groupVolumes" | "halt.store" | "halt.storeUnknown" | "halt.address")[] = [];
  if (instance.group) warnings.push(volumes?.some((v) => v.deletedWithInstance) ? "halt.groupVolumes" : "halt.group");
  if (!hardware) warnings.push("halt.storeUnknown");
  else if (hardware.instanceStore) warnings.push("halt.store");
  if (instance.publicIp) warnings.push("halt.address");
  return warnings;
}

/** Shortens the ID of an instance like i-0a1b…3c02. */
export function shortId(id: string): string {
  return id.length > 12 ? `${id.slice(0, 6)}…${id.slice(-4)}` : id;
}

/** Writes what kind of volume it is, such as "gp3, 100 GB". */
export function volumeText({ type, size }: Volume, language: string): string {
  return `${type}, ${size.toLocaleString(language)} GB`;
}

export type ConsoleLine = { text: string; level?: Level };

/** What the kernel and systemd write about serious problems. They name no level. */
const failure = /Out of memory|Kernel panic|\bBUG:|\bOops:|segfault|I\/O error|Failed to start|Failed with result|Call Trace/i;

/** Splits the console output into lines, without what is meant for a terminal. */
export function consoleLines(text: string): ConsoleLine[] {
  const lines = text.split(/\r?\n/).map(clean);
  while (lines.length && !lines.at(-1)) lines.pop();
  return lines.map((line) => ({ text: line, level: failure.test(line) ? "error" : level(line) }));
}
