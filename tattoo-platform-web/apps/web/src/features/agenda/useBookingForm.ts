import { useQueryClient } from "@tanstack/react-query";

import { m } from "@/paraglide/messages.js";

import type { BookingDraft, BookingErrors } from "./bookingForm.ts";
import { bookingErrorsOf, checkBooking, draftOfBooking } from "./bookingForm.ts";
import type { AgendaSettings } from "./settingsQueries.ts";
import { agendaSettingsQuery, saveAgendaSettings } from "./settingsQueries.ts";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm } from "./useDraftForm.ts";

/** Online booking as typed. `settings` changes only when this form saves. */
function useBookingForm(
  studioSlug: string,
  settings: AgendaSettings,
): DraftForm<BookingDraft, BookingErrors, AgendaSettings> {
  const queryClient = useQueryClient();
  return useDraftForm<BookingDraft, BookingErrors, Partial<AgendaSettings>, AgendaSettings>({
    start: draftOfBooking(settings),
    check: (draft) => checkBooking(draft, settings),
    send: saveAgendaSettings,
    refused: bookingErrorsOf,
    onSaved: (stored) => {
      queryClient.setQueryData(agendaSettingsQuery(studioSlug).queryKey, stored);
      return draftOfBooking(stored);
    },
    failed: () => m.agenda_save_failed(),
  });
}

export { useBookingForm };
