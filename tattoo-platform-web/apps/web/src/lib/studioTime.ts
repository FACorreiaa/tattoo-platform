const MINUTE = 60_000;
const TWO_MINUTES = 120_000;
const HOUR = 3_600_000;
const DAY = 86_400_000;
/** Zone changes are months apart, so the offsets a day and a half either side are those before and after any near one. */
const EITHER_SIDE = 129_600_000;
/** `2027-03-28`, the start of an ISO instant. */
const DAY_LENGTH = 10;
const OFFSET = /GMT(?<sign>[+-])(?<hours>\d{2}):(?<minutes>\d{2})/u;

/** How far `zone` is ahead of UTC at `instant`, in milliseconds. */
function offsetAt(instant: number, zone: string): number {
  const text = new Intl.DateTimeFormat("en-US", { timeZone: zone, timeZoneName: "longOffset" }).format(instant);
  const groups = OFFSET.exec(text)?.groups;
  // At UTC the text says "GMT" alone.
  if (groups === undefined) {
    return 0;
  }
  const ahead = Number(groups["hours"]) * HOUR + Number(groups["minutes"]) * MINUTE;
  return groups["sign"] === "-" ? -ahead : ahead;
}

/** The first minute in `zone` with the offset of `past`, which is after its one change since `start`. */
function changeBetween(start: number, past: number, zone: string): number {
  const offset = offsetAt(past, zone);
  let old = start;
  let change = past;
  while (change - old > MINUTE) {
    const middle = old + Math.floor((change - old) / TWO_MINUTES) * MINUTE;
    if (offsetAt(middle, zone) === offset) {
      change = middle;
    } else {
      old = middle;
    }
  }
  return change;
}

/** `iso` as it reads in the studio, whatever zone the device is in. */
// oxlint-disable-next-line eslint/max-params -- a time, where it is, and how it reads
function formatInStudio(iso: string, zone: string, locale: string, options: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(locale, { ...options, timeZone: zone }).format(new Date(iso));
}

/** The day `iso` falls on in the studio, as the native date input writes it: `2027-03-28`. */
function dayInStudio(iso: string, zone: string): string {
  const instant = Date.parse(iso);
  return new Date(instant + offsetAt(instant, zone)).toISOString().slice(0, DAY_LENGTH);
}

/** The day `count` days after `day`, or before it; both are `2027-03-28`. */
function addDays(day: string, count: number): string {
  // In UTC every day is as long as the next.
  return new Date(Date.parse(day) + count * DAY).toISOString().slice(0, DAY_LENGTH);
}

/**
 * The instant of a wall time in the studio's zone, with the same gap and overlap rules as Go's `WallTime`
 * (internal/features/agenda/slots.go): in a gap, the jump; if it happens twice, the first. `day` is
 * `2027-03-28` and `time` is `01:30`, as the native inputs give them.
 */
function toInstant(day: string, time: string, zone: string): string {
  const wall = Date.parse(`${day}T${time}Z`);
  const before = offsetAt(wall - EITHER_SIDE, zone);
  const after = offsetAt(wall + EITHER_SIDE, zone);
  const early = wall - before;
  const late = wall - after;
  // No change near, before one, or the first of two readings.
  if (offsetAt(early, zone) === before) {
    return new Date(early).toISOString();
  }
  // After the change.
  if (offsetAt(late, zone) === after) {
    return new Date(late).toISOString();
  }
  // A gap: early is past the jump and late is not there yet.
  return new Date(changeBetween(late, early, zone)).toISOString();
}

/** The device's time zone: nearly always the studio's, which only the API's answer says. */
function browserZone(): string {
  return new Intl.DateTimeFormat().resolvedOptions().timeZone;
}

export { addDays, browserZone, dayInStudio, formatInStudio, toInstant };
