import type { components } from "@tp/api-client";
import type { ReactElement } from "react";

import { useLocale } from "@/features/i18n/useLocale.ts";
import { useChunk } from "@/lib/useChunk.ts";
import { m } from "@/paraglide/messages.js";

import type { GuestAsk } from "./GuestAsk.tsx";

type PublicGuestSpot = components["schemas"]["PublicGuestSpot"];

/**
 * "12–20 de janeiro": a spot's days in the page's locale. They are calendar days in the studio's own
 * calendar, so they are read and shown in UTC and never move with the visitor's time zone.
 */
function spotDates(locale: string, spot: PublicGuestSpot): string {
  const format = new Intl.DateTimeFormat(locale, { day: "numeric", month: "long", timeZone: "UTC" });
  return format.formatRange(new Date(`${spot.startsOn}T00:00:00Z`), new Date(`${spot.endsOn}T00:00:00Z`));
}

/** The id of a spot's name in the page: an artist can have several spots. */
function nameId({ artistId, startsOn }: PublicGuestSpot): string {
  return `guest-${artistId}-${startsOn}`;
}

async function loadGuestAsk(): Promise<typeof GuestAsk> {
  const module = await import("./GuestAsk.tsx");
  return module.GuestAsk;
}

/**
 * The guest artists the studio announced, soonest first, each with its days first and the way to ask for them: a
 * quote, or a time once the studio's offer, which comes later, says they take bookings. Nothing when there are none.
 */
function GuestSpots({
  slug,
  spots,
  bookable,
}: {
  slug: string;
  spots: PublicGuestSpot[];
  /** The artists a visitor can ask a time of. */
  bookable: readonly string[];
}): ReactElement | undefined {
  const locale = useLocale();
  const { Part: Ask } = useChunk(loadGuestAsk);
  if (spots.length === 0) {
    return undefined;
  }
  return (
    <ul
      aria-label={m.studio_guest_spots_label()}
      className="mx-auto grid w-full max-w-page gap-4 px-4 pt-12 sm:grid-cols-2 sm:px-6 lg:grid-cols-3"
    >
      {spots.map((spot) => (
        <li key={nameId(spot)} className="flex min-w-0 flex-col gap-1 rounded-md bg-card p-4">
          <span className="font-serif text-2xl font-medium tracking-display">{spotDates(locale, spot)}</span>
          <span id={nameId(spot)} className="text-base break-words text-muted-foreground">
            {m.studio_guest_name({ name: spot.name })}
          </span>
          {/* As tall as the link, so that nothing moves when it comes. */}
          <div className="flex min-h-11">
            {Ask !== undefined && (
              <Ask
                slug={slug}
                artistId={spot.artistId}
                isBookable={bookable.includes(spot.artistId)}
                describedBy={nameId(spot)}
              />
            )}
          </div>
        </li>
      ))}
    </ul>
  );
}

export { GuestSpots };
