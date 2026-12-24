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

/** The guest artists the studio announced, soonest first, each with its days first. Nothing when there are none. */
function GuestSpots({ spots }: { spots: PublicGuestSpot[] }): ReactElement | undefined {
  const locale = useLocale();
  if (spots.length === 0) {
    return undefined;
  }
  return (
    <ul
      aria-label={m.studio_guest_spots_label()}
      className="mx-auto grid w-full max-w-page gap-4 px-4 pt-12 sm:grid-cols-2 sm:px-6 lg:grid-cols-3"
    >
      {spots.map((spot) => (
        <li key={`${spot.name}:${spot.startsOn}`} className="flex min-w-0 flex-col gap-1 rounded-md bg-card p-4">
          <span className="font-serif text-2xl font-medium tracking-display">{spotDates(locale, spot)}</span>
          <span className="text-base break-words text-muted-foreground">
            {m.studio_guest_name({ name: spot.name })}
          </span>
        </li>
      ))}
    </ul>
  );
}

export { GuestSpots };
