import { getLocale } from "@/paraglide/runtime.js";

const MACHINE_ZONE = process.env["TZ"];
const YEAR = 2027;
const JANUARY = 0;

/**
 * Makes `zone` the viewer's zone, whatever the machine's own: Node resets the zone that `Date`
 * and `Intl` default to when `TZ` changes. Undo it with `restoreHostZone` in an `afterEach`.
 */
function setHostZone(zone: string): void {
  process.env["TZ"] = zone;
}

function restoreHostZone(): void {
  if (MACHINE_ZONE === undefined) {
    delete process.env["TZ"];
  } else {
    process.env["TZ"] = MACHINE_ZONE;
  }
}

/** `day` January 2027 in the active locale, built from its parts so no zone can shift it. */
function januaryDay(day: number): string {
  const format = new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long", timeZone: "UTC" });
  return format.format(Date.UTC(YEAR, JANUARY, day));
}

export { januaryDay, restoreHostZone, setHostZone };
