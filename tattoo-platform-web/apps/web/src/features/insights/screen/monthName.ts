const MONTH = /^(?<year>\d{4})-(?<month>0[1-9]|1[0-2])$/u;

/**
 * The first day of a `YYYY-MM` month, in UTC, or undefined when it is not one. Built from its parts and
 * formatted in UTC: `new Date("2026-01")` is midnight UTC, which is still December west of Greenwich.
 */
function firstDay(month: string): Date | undefined {
  const parts = MONTH.exec(month)?.groups;
  if (parts === undefined) {
    return undefined;
  }
  return new Date(Date.UTC(Number(parts["year"]), Number(parts["month"]) - 1, 1));
}

/** Names the API's `YYYY-MM` months in `locale`: `dez.` when short, `dezembro de 2026` when long. */
function monthNamer(locale: string, style: "long" | "short"): (month: string) => string {
  const format = new Intl.DateTimeFormat(locale, {
    month: style,
    timeZone: "UTC",
    ...(style === "long" ? { year: "numeric" } : {}),
  });
  return (month) => {
    const day = firstDay(month);
    return day === undefined ? month : format.format(day);
  };
}

export { monthNamer };
