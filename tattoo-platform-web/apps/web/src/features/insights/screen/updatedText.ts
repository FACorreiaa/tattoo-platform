import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

function sameDay(one: Date, other: Date): boolean {
  return (
    one.getFullYear() === other.getFullYear() &&
    one.getMonth() === other.getMonth() &&
    one.getDate() === other.getDate()
  );
}

/**
 * "Atualizado às 03:00": when the engagement job last worked out the statuses, on the viewer's clock. A
 * run on an earlier day says the day too, and a studio whose job never ran (`null`) is told so.
 */
function updatedText(computedAt: string | null, now: number = Date.now()): string {
  if (computedAt === null) {
    return m.insights_not_computed();
  }
  const at = new Date(computedAt);
  const locale = getLocale();
  const time = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit" }).format(at);
  if (sameDay(at, new Date(now))) {
    return m.insights_updated({ time });
  }
  const day = new Intl.DateTimeFormat(locale, { day: "numeric", month: "long" }).format(at);
  return m.insights_updated_on({ day, time });
}

export { updatedText };
