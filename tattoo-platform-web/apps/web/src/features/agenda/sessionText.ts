import { formatCents } from "@/lib/euros.ts";
import { clockTime, dayTitle } from "@/lib/studioText.ts";
import { dayInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { isClosed } from "./sessionActions.ts";

/** "segunda-feira, 4 de janeiro, 11:00", in the studio's zone. */
function startText(startsAt: string, timeZone: string, today: string): string {
  return `${dayTitle(dayInStudio(startsAt, timeZone), today)}, ${clockTime(startsAt, timeZone)}`;
}

/** "11:00 – 12:00", in the studio's zone. */
function hoursText({ startsAt, endsAt }: Appointment, timeZone: string): string {
  return `${clockTime(startsAt, timeZone)} – ${clockTime(endsAt, timeZone)}`;
}

/** "segunda-feira, 4 de janeiro", in the studio's zone. */
function dayText({ startsAt }: Appointment, timeZone: string, today: string): string {
  return dayTitle(dayInStudio(startsAt, timeZone), today);
}

/** "segunda-feira, 4 de janeiro, 11:00 – 12:00", in the studio's zone. */
function whenText(session: Appointment, timeZone: string, today: string): string {
  return `${dayText(session, timeZone, today)}, ${hoursText(session, timeZone)}`;
}

/** "80 €", "desde 450 €" for a starting price, or that there is none yet. */
function priceText({ priceCents, priceFrom }: Appointment): string {
  if (priceCents === undefined) {
    return m.session_price_none();
  }
  const amount = formatCents(priceCents);
  return priceFrom ? m.services_price_from({ amount }) : amount;
}

/** The deposit; where there is no box to say that it is paid, with that. */
function depositText(session: Appointment): string | undefined {
  if (session.depositCents === 0) {
    return undefined;
  }
  const amount = formatCents(session.depositCents);
  return isClosed(session) && session.depositPaid ? m.session_deposit_paid_fact({ amount }) : amount;
}

export { dayText, depositText, hoursText, priceText, startText, whenText };
