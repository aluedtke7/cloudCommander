import type { Range } from "../../bindings/github.com/aluedtke7/cloudCommander/internal/period";

const day = 24;
/** The periods the user can choose everywhere, in hours. */
export const periods = [1, 3, 6, 12, day, 2 * day, 3 * day, 7 * day, 14 * day, 30 * day, 60 * day, 90 * day];

/** The period in something that has more, such as a filter. */
export const rangeOf = ({ hours, from, to }: Range): Range => ({ hours, from, to });

/** Is the same for equal periods, unlike the objects. */
export const rangeKey = (range: Range): string => JSON.stringify(rangeOf(range));

/** Whether a period is one the user has chosen by hand. */
export const isCustom = ({ from, to }: Range): boolean => !!from && !!to;

const minute = 60_000;

/** The user picks minutes, and the last one belongs to the period. */
export const endOfMinute = (time: string): string => new Date((Math.floor(new Date(time).getTime() / minute) + 1) * minute - 1).toISOString();

/** The begin and the end of a period. */
export function boundsOf({ hours, from, to }: Range, now: number): { from: Date; to: Date } {
  return from && to ? { from: new Date(from), to: new Date(to) } : { from: new Date(now - hours * 3_600_000), to: new Date(now) };
}
