import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";

import type { AgendaArtist } from "./agendaQueries.ts";
import type { BookContext, BookDraft, BookErrors } from "./bookDraft.ts";
import { startBooking } from "./bookDraft.ts";
import { rememberBooked } from "./bookedNote.ts";
import { bookErrorsOf, bookFailure } from "./bookRefusals.ts";
import { checkBooking } from "./bookSession.ts";
import type { AppointmentInput, AppointmentSaved } from "./sessionQueries.ts";
import { bookSession } from "./sessionQueries.ts";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm } from "./useDraftForm.ts";
import { useRefreshSessions } from "./useRefreshSessions.ts";

interface Booking {
  studioSlug: string;
  /** The signed-in user's: `/me` gives no id, and an email is one user's alone. */
  email: string;
  timeZone: string;
  phoneCountry: BookContext["phoneCountry"];
  /** At least one. */
  artists: readonly AgendaArtist[];
  /** The ones that can still be chosen. */
  services: BookContext["services"];
  /** The lead it is for. */
  lead: BookContext["lead"];
}

/** The new session as typed. Booked, its page opens in place of the form, so back does not return to it. */
function useBookForm({
  studioSlug,
  email,
  timeZone,
  phoneCountry,
  artists,
  services,
  lead,
}: Booking): DraftForm<BookDraft, BookErrors, AppointmentSaved> {
  const navigate = useNavigate();
  const refresh = useRefreshSessions(studioSlug, lead?.id);
  const own = artists.find((artist) => artist.email === email) ?? artists[0];
  const form = useDraftForm<BookDraft, BookErrors, AppointmentInput, AppointmentSaved>({
    start: startBooking(own?.userId ?? ""),
    check: (draft) => checkBooking(draft, { timeZone, phoneCountry, services, lead }),
    send: bookSession,
    // With one artist there is no field to say it on.
    refused: (code) => (code === "artist_not_found" && artists.length === 1 ? undefined : bookErrorsOf(code)),
    onSaved: (saved, sent) => {
      rememberBooked(saved, sent, { timeZone, lead });
      refresh();
      return sent;
    },
    failed: bookFailure,
  });
  const appointmentId = form.savedValue?.appointment.id;
  // Here and not in the save: someone who has left the page is not taken to the session.
  useEffect(() => {
    if (appointmentId !== undefined) {
      void navigate({ to: "/app/agenda/$appointmentId", params: { appointmentId }, replace: true });
    }
  }, [appointmentId, navigate]);
  return { ...form, isPending: form.isPending || appointmentId !== undefined };
}

export type { Booking };
export { useBookForm };
