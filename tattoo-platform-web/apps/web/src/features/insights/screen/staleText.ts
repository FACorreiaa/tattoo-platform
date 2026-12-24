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
 * "Atualizado a 17 de dezembro às 03:00": said only when the engagement job, which runs every night, has not
 * worked out the statuses today on the viewer's clock. A studio whose job never ran (`null`) is told so.
 */
function staleText(computedAt: string | null, now: number = Date.now()): string | undefined {
  if (computedAt === null) {
    return m.insights_not_computed();
  }
  const at = new Date(computedAt);
  if (sameDay(at, new Date(now))) {
    return undefined;
  }
  const locale = getLocale();
  const time = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit" }).format(at);
  const day = new Intl.DateTimeFormat(locale, { day: "numeric", month: "long" }).format(at);
  return m.insights_updated_on({ day, time });
}

export { staleText };
