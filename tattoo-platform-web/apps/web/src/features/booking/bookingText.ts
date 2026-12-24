import { formatCents } from "@/lib/euros.ts";
import { clockTime, dayTitle, formatDuration } from "@/lib/studioText.ts";
import { browserZone, dayInStudio } from "@/lib/studioTime.ts";
import { m } from "@/paraglide/messages.js";

import type { PublicBooking, PublicService } from "./bookingApi.ts";

function priceText({ priceCents, priceFrom }: Pick<PublicService, "priceCents" | "priceFrom">): string {
  const amount = formatCents(priceCents);
  return priceFrom ? m.services_price_from({ amount }) : amount;
}

/** The price, "desde" when it is a starting price, the duration, and the deposit when there is one. */
function serviceFacts(service: PublicService): string {
  const { durationMinutes, depositCents } = service;
  return [
    priceText(service),
    formatDuration(durationMinutes),
    ...(depositCents === 0 ? [] : [m.services_deposit({ amount: formatCents(depositCents) })]),
  ].join(" · ");
}

function todayIn(timeZone: string): string {
  return dayInStudio(new Date().toISOString(), timeZone);
}

/** "terça-feira, 5 de janeiro, 10:00 às 12:00", as the studio's clocks show it. */
function sessionTime({ startsAt, endsAt, timeZone }: { startsAt: string; endsAt: string; timeZone: string }): string {
  return m.book_when_range({
    day: dayTitle(dayInStudio(startsAt, timeZone), todayIn(timeZone)),
    start: clockTime(startsAt, timeZone),
    end: clockTime(endsAt, timeZone),
  });
}

/** "quarta-feira, 6 de janeiro, 10:00", as the studio's clocks show it. */
function momentText(iso: string, timeZone: string): string {
  return m.book_sent_until({
    day: dayTitle(dayInStudio(iso, timeZone), todayIn(timeZone)),
    time: clockTime(iso, timeZone),
  });
}

/** The zones with a name of their own, as the mail has them (`date.zone.*` in the API's catalogues). */
const ZONES: Readonly<Record<string, () => string>> = {
  "Europe/Lisbon": () => m.book_zone_lisbon(),
  "Europe/London": () => m.book_zone_london(),
  "Atlantic/Azores": () => m.book_zone_azores(),
  "Atlantic/Canary": () => m.book_zone_canary(),
  "Atlantic/Madeira": () => m.book_zone_madeira(),
};

/** Says whose the times are when this browser is in another zone; undefined when it is in the studio's. */
function zoneNote(timeZone: string): string | undefined {
  if (browserZone() === timeZone) {
    return undefined;
  }
  const city = timeZone.slice(timeZone.lastIndexOf("/") + 1).replaceAll("_", " ");
  return m.book_zone_note({ zone: ZONES[timeZone]?.() ?? m.book_zone({ city }) });
}

/** Whether a visitor can ask for a time at all. `open` is only the studio's setting: with no artist there is no time. */
function takesBookings({ open, artists }: PublicBooking): boolean {
  return open && artists.length > 0;
}

export { momentText, priceText, serviceFacts, sessionTime, takesBookings, todayIn, zoneNote };
