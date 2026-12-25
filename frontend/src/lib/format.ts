/** Writes an account ID in groups of four, like the AWS console. */
export function accountId(id: string): string {
  return id.replace(/^(\d{4})(\d{4})(\d{4})$/, "$1-$2-$3");
}

/** Splits a duration into full hours and minutes, never negative. */
export function hoursAndMinutes(milliseconds: number): { hours: string; minutes: string } {
  const minutes = Math.max(0, Math.floor(milliseconds / 60_000));
  return { hours: String(Math.floor(minutes / 60)), minutes: String(minutes % 60) };
}

/** Returns the message of anything that was thrown. */
export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
