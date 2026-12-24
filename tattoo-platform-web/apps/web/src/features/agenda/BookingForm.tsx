import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Checkbox } from "@/ui/Checkbox.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { BookingGaps } from "./BookingGaps.tsx";
import { SaveBar } from "./SaveBar.tsx";
import type { AgendaSettings } from "./settingsQueries.ts";
import { useBookingForm } from "./useBookingForm.ts";
import { useSetField } from "./useDraftForm.ts";

/** The switch of online booking, what is missing for it to work, and its limits. */
function BookingForm({ studioSlug, settings }: { studioSlug: string; settings: AgendaSettings }): ReactElement {
  const form = useBookingForm(studioSlug, settings);
  const { draft, change, errors, submit, fieldsRef } = form;
  const setOpen = useSetField(change, "isOpen");
  const setNotice = useSetField(change, "notice");
  const setHorizon = useSetField(change, "horizon");
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-6">
      <div ref={fieldsRef} className="flex flex-col gap-6">
        <div>
          <Checkbox
            label={m.agenda_booking_open_label()}
            description={m.agenda_booking_open_hint()}
            isSelected={draft.isOpen}
            onChange={setOpen}
          />
        </div>
        {draft.isOpen ? <BookingGaps studioSlug={studioSlug} /> : undefined}
        <div className="grid items-start gap-x-4 gap-y-6 sm:grid-cols-2">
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
      </div>
      <SaveBar form={form} label={m.agenda_booking_save()} saved={m.agenda_booking_saved()} />
    </form>
  );
}

export { BookingForm };
