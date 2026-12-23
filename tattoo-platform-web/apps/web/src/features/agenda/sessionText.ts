import { formatCents } from "@/lib/euros.ts";
import { dayInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { clockTime, dayTitle } from "./agendaText.ts";

/** "segunda-feira, 4 de janeiro, 11:00", in the studio's zone. */
function startText(startsAt: string, timeZone: string, today: string): string {
  return `${dayTitle(dayInStudio(startsAt, timeZone), today)}, ${clockTime(startsAt, timeZone)}`;
}

/** "segunda-feira, 4 de janeiro, 11:00 – 12:00", in the studio's zone. The hours stay on one line. */
function whenText({ startsAt, endsAt }: Appointment, timeZone: string, today: string): string {
  return `${startText(startsAt, timeZone, today)}\u00A0–\u00A0${clockTime(endsAt, timeZone)}`;
}

/** "80 €", "desde 450 €" for a starting price, or that there is none yet. */
function priceText({ priceCents, priceFrom }: Appointment): string {
  if (priceCents === undefined) {
    return m.session_price_none();
  }
  const amount = formatCents(priceCents);
  return priceFrom ? m.services_price_from({ amount }) : amount;
}

export { priceText, startText, whenText };
