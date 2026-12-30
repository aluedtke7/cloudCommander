/** Writes an account ID in groups of four, like the AWS console. */
export function accountId(id: string): string {
  return id.replace(/^(\d{4})(\d{4})(\d{4})$/, "$1-$2-$3");
}

/** Splits a duration into full hours and minutes, never negative. */
export function hoursAndMinutes(milliseconds: number): { hours: string; minutes: string } {
  const minutes = Math.max(0, Math.floor(milliseconds / 60_000));
  return { hours: String(Math.floor(minutes / 60)), minutes: String(minutes % 60) };
}

/** Writes a duration with its two largest units, such as "14 min 22 s". */
export function duration(milliseconds: number, language: string): string {
  const seconds = Math.max(0, milliseconds) / 1000;
  if (seconds < 10) {
    return `${seconds.toLocaleString(language, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} s`;
  }
  const whole = Math.round(seconds);
  const [d, h, min, s] = [Math.floor(whole / 86400), Math.floor(whole / 3600) % 24, Math.floor(whole / 60) % 60, whole % 60];
  if (d) return `${d} d ${h} h`;
  if (h) return `${h} h ${min} min`;
  if (min) return `${min} min ${s} s`;
  return `${s} s`;
}

/** Writes a duration that may be very short, such as "198 ms". */
export function milliseconds(value: number, language: string): string {
  if (Math.round(value) >= 1000) return duration(value, language);
  return `${value.toLocaleString(language, { maximumFractionDigits: value < 10 ? 1 : 0 })} ms`;
}

/** Writes a point in time in the zone of the computer. */
export function dateTime(date: Date, language: string, seconds = false): string {
  return date.toLocaleString(language, {
    day: "2-digit",
    month: "2-digit",
    ...(date.getFullYear() !== new Date().getFullYear() && { year: "numeric" }),
    hour: "2-digit",
    minute: "2-digit",
    ...(seconds && { second: "2-digit" }),
  });
}

/** Writes a point in time as the value of an input of type datetime-local. */
export function localInput(date: Date): string {
  const two = (n: number) => String(n).padStart(2, "0");
  const day = [date.getFullYear(), two(date.getMonth() + 1), two(date.getDate())].join("-");
  return `${day}T${two(date.getHours())}:${two(date.getMinutes())}`;
}

/** Shortens generated names, which are UUIDs, to their first part. */
export function shortName(name: string): string {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-/.test(name) ? name.slice(0, 8) : name;
}

/** Names an execution together with its state machine. */
export function executionName(arn: string): string {
  const [machine, name] = arn.split(":").slice(-2);
  return `${machine} / ${shortName(name)}`;
}

/** Names a secret. AWS adds a hyphen and six characters to the name in the ARN. */
export function secretName(arn: string): string {
  return arn.slice(arn.indexOf(":secret:") + ":secret:".length).replace(/-[A-Za-z0-9]{6}$/, "");
}

/** Names an ECS task briefly. */
export function taskName(arn: string): string {
  return `Task ${nameOf(arn).slice(0, 8)}`;
}

/** Writes where something belongs, from the outside in. */
export function path(parts: string[]): string {
  return parts.join(" › ");
}

/** Writes a size with a unit that keeps the number short. */
export function bytes(size: number, language: string): string {
  const units = ["B", "KB", "MB", "GB", "TB"];
  const unit = Math.min(units.length - 1, size > 0 ? Math.floor(Math.log2(size) / 10) : 0);
  return `${(size / 1024 ** unit).toLocaleString(language, { maximumFractionDigits: 1 })} ${units[unit]}`;
}

/** Names the role or user behind the ARN of a session, without what AWS adds for SSO. */
export function roleOf(identity: string): string {
  // The path of a user comes before its name.
  if (/^arn:[^:]+:iam::\d+:user\//.test(identity)) return nameOf(identity);
  const [, name = identity] = identity.split("/");
  return name.replace(/^AWSReservedSSO_(.+)_[0-9a-f]+$/, "$1");
}

/** Returns the last part of an ARN. */
export function nameOf(arn: string): string {
  return arn.slice(Math.max(arn.lastIndexOf(":"), arn.lastIndexOf("/")) + 1);
}

/** Returns the name of a repository in ECR. It may contain slashes. */
export function repositoryName(arn: string): string {
  return arn.slice(arn.indexOf(":repository/") + ":repository/".length);
}

/** Returns the message of anything that was thrown. */
export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
