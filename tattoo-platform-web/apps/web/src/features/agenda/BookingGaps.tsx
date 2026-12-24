import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { AgendaArtist } from "./agendaQueries.ts";
import { artistsQuery } from "./agendaQueries.ts";
import { PAGE_LINK } from "./pageLink.ts";
import { servicesQuery } from "./serviceQueries.ts";

/** As the API has it (`takesBookings` in `internal/features/agenda/booking.go`). */
function takesBookings({ bookableOnline, displayName, rules }: AgendaArtist): boolean {
  return bookableOnline && displayName !== null && rules.length > 0;
}

/** What is missing for anyone to book, once booking is open; nothing when someone could, or before that is known. */
function BookingGaps({ studioSlug }: { studioSlug: string }): ReactElement | undefined {
  const { data: artists } = useQuery(artistsQuery(studioSlug));
  const { data: services } = useQuery(servicesQuery(studioSlug));
  const needsArtist = artists !== undefined && !artists.some((artist) => takesBookings(artist));
  const needsService =
    services !== undefined && !services.some(({ archived, bookableOnline }) => bookableOnline && !archived);
  if (!needsArtist && !needsService) {
    return undefined;
  }
  return (
    <div className="flex flex-col gap-1 rounded-md bg-card p-4 text-base">
      <p className="font-semibold">{m.agenda_booking_gap_title()}</p>
      <ul className="list-disc pl-5">
        {needsArtist ? <li>{m.agenda_booking_gap_artist()}</li> : undefined}
        {needsService ? <li>{m.agenda_booking_gap_service()}</li> : undefined}
      </ul>
      {needsService ? (
        <Link to="/app/services" className={PAGE_LINK}>
          {m.services_title()}
        </Link>
      ) : undefined}
    </div>
  );
}

export { BookingGaps };
