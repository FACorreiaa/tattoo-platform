import { useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";

import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { AgendaArtist } from "./agendaQueries.ts";
import { rememberBooked } from "./bookedNote.ts";
import type { BookContext, BookDraft, BookErrors } from "./bookSession.ts";
import { bookErrorsOf, checkBooking, startBooking } from "./bookSession.ts";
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
  /** At least one. */
  artists: readonly AgendaArtist[];
  /** The ones that can still be chosen. */
  services: BookContext["services"];
  intakeId: string | undefined;
}

/** The new session as typed. Booked, its page opens in place of the form, so back does not return to it. */
function useBookForm({
  studioSlug,
  email,
  timeZone,
  artists,
  services,
  intakeId,
}: Booking): DraftForm<BookDraft, BookErrors, AppointmentSaved> {
  const navigate = useNavigate();
  const refresh = useRefreshSessions(studioSlug, intakeId);
  const own = artists.find((artist) => artist.email === email) ?? artists[0];
  const form = useDraftForm<BookDraft, BookErrors, AppointmentInput, AppointmentSaved>({
    start: startBooking(own?.userId ?? ""),
    check: (draft) => checkBooking(draft, { timeZone, services, intakeId }),
    send: bookSession,
    // With one artist there is no field to say it on.
    refused: (code) => (code === "artist_not_found" && artists.length === 1 ? undefined : bookErrorsOf(code)),
    onSaved: (saved, sent) => {
      rememberBooked(saved);
      refresh();
      return sent;
    },
    failed: (error) => (codeOf(error) === "invalid_transition" ? m.session_lead_archived() : m.session_book_failed()),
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
