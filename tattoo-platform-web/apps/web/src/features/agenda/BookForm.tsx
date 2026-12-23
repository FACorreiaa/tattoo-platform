import type { ReactElement } from "react";

import type { Intake } from "@/features/intakes/intakeQueries.ts";
import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";

import { SaveBar } from "./SaveBar.tsx";
import { TimeFields } from "./TimeFields.tsx";
import type { Booking } from "./useBookForm.ts";
import { useBookForm } from "./useBookForm.ts";
import { useSetField } from "./useDraftForm.ts";
import { WhoFields } from "./WhoFields.tsx";
import { WorkFields } from "./WorkFields.tsx";

interface BookFormProps extends Omit<Booking, "intakeId"> {
  /** The lead it is for. */
  lead: Intake | undefined;
}

/** A new session: who it is for, what it is, and when. */
function BookForm({ lead, ...booking }: BookFormProps): ReactElement {
  const { artists, services, studioSlug, timeZone } = booking;
  const form = useBookForm({ ...booking, intakeId: lead?.id });
  const { draft, change, patch, errors, fieldsRef, submit } = form;
  const setNote = useSetField(change, "note");
  return (
    <form noValidate onSubmit={submit} className="flex max-w-(--container-prose) flex-col gap-8">
      <div ref={fieldsRef} className="flex flex-col gap-6">
        <WhoFields lead={lead} studioSlug={studioSlug} draft={draft} change={change} patch={patch} errors={errors} />
        <WorkFields services={services} draft={draft} change={change} patch={patch} errors={errors} />
        <TimeFields draft={draft} patch={patch} errors={errors} timeZone={timeZone} artists={artists} />
        <TextArea
          label={m.session_note_label()}
          description={m.agenda_time_off_note_hint()}
          value={draft.note}
          onChange={setNote}
          error={errors.note}
        />
      </div>
      <SaveBar form={form} variant="primary" label={m.session_book()} saved={m.session_booked()} />
    </form>
  );
}

export { BookForm };
