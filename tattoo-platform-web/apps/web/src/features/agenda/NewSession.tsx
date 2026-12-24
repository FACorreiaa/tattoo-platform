import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { BookForm } from "./BookForm.tsx";
import { FormSkeleton } from "./FormSkeleton.tsx";
import { LeadArchived } from "./LeadSummary.tsx";
import { useBookingNeeds } from "./useBookingNeeds.ts";

/** The form, once the artists, the services and the lead are here, or why there is none. */
function NewSession({ studioSlug, email }: { studioSlug: string; email: string }): ReactElement {
  const { agenda, services, lead, isLeadGone, error, refetch } = useBookingNeeds(studioSlug);
  if (isLeadGone) {
    return <ErrorNote>{m.inbox_not_found()}</ErrorNote>;
  }
  if (error !== undefined) {
    return <AgendaFailed error={error} failed={m.session_prepare_failed} refetch={refetch} />;
  }
  if (agenda === undefined || services === undefined || lead === "pending") {
    return <FormSkeleton />;
  }
  if (lead?.status === "archived") {
    return <LeadArchived lead={lead} />;
  }
  if (agenda.artists.length === 0) {
    return <p className="text-base text-muted-foreground">{m.agenda_no_artists()}</p>;
  }
  const { artists, phoneCountry, timeZone } = agenda;
  return (
    <BookForm
      studioSlug={studioSlug}
      email={email}
      artists={artists}
      timeZone={timeZone}
      phoneCountry={phoneCountry}
      services={services}
      lead={lead}
    />
  );
}

export { NewSession };
