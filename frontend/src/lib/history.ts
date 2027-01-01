type History = (number | null)[] | null | undefined;

/** Adds the numbers of a history. Something without any was not used. */
export const totalOf = (history: History): number => (history ?? []).reduce<number>((sum, n) => sum + (n ?? 0), 0);

/** When the first number above zero was counted, in milliseconds since 1970. */
export function firstTime(history: History, start: string, step: number): number | undefined {
  const i = (history ?? []).findIndex((n) => !!n);
  return i < 0 ? undefined : new Date(start).getTime() + i * step * 1000;
}
