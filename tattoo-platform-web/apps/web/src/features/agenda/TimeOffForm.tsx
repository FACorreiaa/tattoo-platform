import { useQueryClient } from "@tanstack/react-query";
import type { ReactElement, SubmitEvent } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { DateField } from "@/ui/DateField.tsx";
import { TextField } from "@/ui/TextField.tsx";
import { TimeField } from "@/ui/TimeField.tsx";

import type { BusyBlock, BusyBlockInput } from "./agendaQueries.ts";
import { addTimeOff, agendaKey } from "./agendaQueries.ts";
import { SaveBar } from "./SaveBar.tsx";
import type { TimeOffDraft, TimeOffErrors } from "./timeOffForm.ts";
import { checkTimeOff, formatBlock, NO_TIME_OFF, timeOffErrorsOf } from "./timeOffForm.ts";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm, useSetField } from "./useDraftForm.ts";

interface TimeOffFormProps {
  studioSlug: string;
  artistId: string;
  timeZone: string;
}

/** Time off as typed; saved, it is blank again and the list is read again. */
function useTimeOffForm({
  studioSlug,
  artistId,
  timeZone,
}: TimeOffFormProps): DraftForm<TimeOffDraft, TimeOffErrors, BusyBlock> {
  const queryClient = useQueryClient();
  return useDraftForm<TimeOffDraft, TimeOffErrors, BusyBlockInput, BusyBlock>({
    start: NO_TIME_OFF,
    check: (draft) => checkTimeOff(draft, { artistId, timeZone }),
    send: addTimeOff,
    refused: timeOffErrorsOf,
    onSaved: () => {
      void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
      return NO_TIME_OFF;
    },
    failed: () => m.agenda_save_failed(),
  });
}

/** Adds time off, typed in the studio's zone. */
function TimeOffForm(props: TimeOffFormProps): ReactElement {
  const { timeZone } = props;
  const form = useTimeOffForm(props);
  const { draft, change, errors, savedValue, submit, fieldsRef } = form;
  const setStartDay = useSetField(change, "startDay");
  const setStartTime = useSetField(change, "startTime");
  const setEndDay = useSetField(change, "endDay");
  const setEndTime = useSetField(change, "endTime");
  const setNote = useSetField(change, "note");
  const send = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      submit();
    },
    [submit],
  );
  // Said with its dates: past the six weeks listed, the list itself does not show that it was saved.
  const saved = savedValue === undefined ? "" : m.agenda_time_off_added({ when: formatBlock(savedValue, timeZone) });
  return (
    <form
      noValidate
      aria-label={m.agenda_time_off_add_title()}
      onSubmit={send}
      className="flex flex-col gap-6 rounded-lg border border-border p-4"
    >
      <div className="flex flex-col gap-2">
        <h4 className="text-base font-semibold">{m.agenda_time_off_add_title()}</h4>
        <p className="text-sm text-muted-foreground">{m.agenda_time_off_hint()}</p>
      </div>
      <div ref={fieldsRef} className="flex flex-col gap-6">
        <div className="grid grid-cols-2 items-start gap-x-3 gap-y-6">
          <DateField
            label={m.agenda_time_off_start_day()}
            value={draft.startDay}
            onChange={setStartDay}
            error={errors.startDay}
            className="min-w-0"
          />
          <TimeField
            label={m.agenda_time_off_start_time()}
            value={draft.startTime}
            onChange={setStartTime}
            error={errors.startTime}
            className="min-w-0"
          />
          <DateField
            label={m.agenda_time_off_end_day()}
            value={draft.endDay}
            onChange={setEndDay}
            error={errors.endDay}
            className="min-w-0"
          />
          <TimeField
            label={m.agenda_time_off_end_time()}
            value={draft.endTime}
            onChange={setEndTime}
            error={errors.endTime}
            className="min-w-0"
          />
        </div>
        <TextField
          label={m.agenda_time_off_note()}
          description={m.agenda_time_off_note_hint()}
          autoComplete="off"
          value={draft.note}
          onChange={setNote}
          error={errors.note}
        />
      </div>
      <SaveBar form={form} label={m.agenda_time_off_add()} saved={saved} />
    </form>
  );
}

export { TimeOffForm };
