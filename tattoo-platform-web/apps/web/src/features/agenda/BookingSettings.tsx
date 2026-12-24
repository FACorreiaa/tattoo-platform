import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";

import { BookingForm } from "./BookingForm.tsx";
import { agendaSettingsQuery } from "./settingsQueries.ts";
import { SettingsSection } from "./SettingsSection.tsx";

/** Whether clients can ask for a time online, how soon and how far ahead. The owner's alone. */
function BookingSettings({ studioSlug }: { studioSlug: string }): ReactElement {
  const { data, isPending, error } = useQuery(agendaSettingsQuery(studioSlug));
  return (
    <SettingsSection id="agenda-booking-title" title={m.agenda_booking_title()} lead={m.agenda_booking_lead()}>
      {data === undefined ? (
        <LoadState isPending={isPending} error={error} failed={m.agenda_booking_failed} />
      ) : (
        <BookingForm studioSlug={studioSlug} settings={data} />
      )}
    </SettingsSection>
  );
}

export { BookingSettings };
