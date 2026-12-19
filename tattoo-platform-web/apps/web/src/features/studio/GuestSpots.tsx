import type { components } from "@tp/api-client";
import type { ReactElement } from "react";

import { useLocale } from "@/features/i18n/useLocale.ts";
import { m } from "@/paraglide/messages.js";

type PublicGuestSpot = components["schemas"]["PublicGuestSpot"];

/**
 * "12–20 de janeiro": a spot's days in the page's locale. They are calendar days in the studio's own
 * calendar, so they are read and shown in UTC and never move with the visitor's time zone.
 */
function spotDates(locale: string, spot: PublicGuestSpot): string {
  const format = new Intl.DateTimeFormat(locale, { day: "numeric", month: "long", timeZone: "UTC" });
  return format.formatRange(new Date(`${spot.startsOn}T00:00:00Z`), new Date(`${spot.endsOn}T00:00:00Z`));
}

/** The guest artists the studio announced, soonest first, one line each. Nothing when there are none. */
function GuestSpots({ spots }: { spots: PublicGuestSpot[] }): ReactElement | undefined {
  const locale = useLocale();
  if (spots.length === 0) {
    return undefined;
  }
  return (
    <ul aria-label={m.studio_guest_spots_label()} className="flex flex-col gap-2 text-lg">
      {spots.map((spot) => (
        <li key={`${spot.name}:${spot.startsOn}`}>
          {m.studio_guest_spot({ name: spot.name, dates: spotDates(locale, spot) })}
        </li>
      ))}
    </ul>
  );
}

export { GuestSpots };
