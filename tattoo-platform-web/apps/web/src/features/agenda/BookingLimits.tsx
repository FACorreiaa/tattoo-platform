import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback, useMemo } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";
import { TextField } from "@/ui/TextField.tsx";

import type { AgendaSettings } from "./agendaQueries.ts";
import { agendaSettingsQuery, saveAgendaSettings } from "./agendaQueries.ts";
import type { BookingDraft, BookingErrors } from "./bookingForm.ts";
import { bookingErrorsOf, checkBooking, draftOfBooking } from "./bookingForm.ts";
import { SaveBar } from "./SaveBar.tsx";
import { useDraftForm, useSetField } from "./useDraftForm.ts";

const HEADING_ID = "agenda-booking-title";

function LimitsForm({ studioSlug, settings }: { studioSlug: string; settings: AgendaSettings }): ReactElement {
  const queryClient = useQueryClient();
  const start = useMemo(() => draftOfBooking(settings), [settings]);
  const form = useDraftForm<BookingDraft, BookingErrors, AgendaSettings, AgendaSettings>({
    start,
    check: (draft) => checkBooking(draft, settings),
    send: saveAgendaSettings,
    refused: bookingErrorsOf,
    onSaved: (stored) => {
      queryClient.setQueryData(agendaSettingsQuery(studioSlug).queryKey, stored);
      return draftOfBooking(stored);
    },
    failed: () => m.agenda_save_failed(),
  });
  const { draft, change, errors, submit, fieldsRef } = form;
  const setNotice = useSetField(change, "notice");
  const setHorizon = useSetField(change, "horizon");
  const send = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      submit();
    },
    [submit],
  );
  return (
    <form noValidate onSubmit={send} className="flex flex-col gap-6">
      <div ref={fieldsRef} className="grid items-start gap-x-4 gap-y-6 sm:grid-cols-2">
        <TextField
          label={m.agenda_notice_label()}
          description={m.agenda_notice_hint()}
          inputMode="numeric"
          autoComplete="off"
          value={draft.notice}
          onChange={setNotice}
          error={errors.notice}
        />
        <TextField
          label={m.agenda_horizon_label()}
          description={m.agenda_horizon_hint()}
          inputMode="numeric"
          autoComplete="off"
          value={draft.horizon}
          onChange={setHorizon}
          error={errors.horizon}
        />
      </div>
      <SaveBar form={form} label={m.agenda_booking_save()} saved={m.agenda_booking_saved()} />
    </form>
  );
}

/** How soon and how far ahead a client will be able to book online. The owner's alone. */
function BookingLimits({ studioSlug }: { studioSlug: string }): ReactElement {
  const { data, isPending, error } = useQuery(agendaSettingsQuery(studioSlug));
  return (
    <section aria-labelledby={HEADING_ID} className="flex max-w-(--container-prose) flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h2 id={HEADING_ID} className="text-xl font-semibold">
          {m.agenda_booking_title()}
        </h2>
        <p className="text-base text-muted-foreground">{m.agenda_booking_lead()}</p>
      </div>
      {data === undefined ? (
        <LoadState isPending={isPending} error={error} failed={m.agenda_booking_failed} />
      ) : (
        <LimitsForm studioSlug={studioSlug} settings={data} />
      )}
    </section>
  );
}

export { BookingLimits };
