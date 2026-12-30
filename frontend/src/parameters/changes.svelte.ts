import { Changes } from "../lib/changes.svelte";

export const changes = new Changes();

/**
 * How long a list waits before it looks again. A list needs many calls, and everybody
 * in the account shares those that AWS allows. Only after a change, it hurries.
 */
export function listPause(): number {
  return changes.settling ? 20_000 : 300_000;
}
