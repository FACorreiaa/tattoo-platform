import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { TextArea } from "@/ui/TextArea.tsx";

import type { BookContext, BookDraft, BookErrors } from "./bookDraft.ts";
import { bookingReach } from "./bookingReach.ts";
import { NotifyClient } from "./NotifyClient.tsx";
import type { ChangeField } from "./useDraftForm.ts";
import { useSetField } from "./useDraftForm.ts";

interface BookExtrasProps extends Pick<BookContext, "lead" | "timeZone"> {
  draft: BookDraft;
  change: ChangeField<BookDraft>;
  errors: BookErrors;
}

/** The note, and whether the client is told, once it is known who that is and while the session is not in the past. */
function BookExtras({ draft, change, errors, lead, timeZone }: BookExtrasProps): ReactElement {
  const setNote = useSetField(change, "note");
  const setTold = useSetField(change, "isTold");
  return (
    <>
      <TextArea
        label={m.session_note_label()}
        description={m.agenda_time_off_note_hint()}
        value={draft.note}
        onChange={setNote}
        error={errors.note}
      />
      <NotifyClient reach={bookingReach(draft, { lead, timeZone })} isSelected={draft.isTold} onChange={setTold} />
    </>
  );
}

export { BookExtras };
