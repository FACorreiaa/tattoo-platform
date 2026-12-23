import type { ReactElement } from "react";
import { useEffect } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextArea } from "@/ui/TextArea.tsx";

import { personOf } from "./agendaText.ts";
import type { Declining } from "./useDeclineForm.ts";
import { useDeclineForm } from "./useDeclineForm.ts";
import { useSetField } from "./useDraftForm.ts";

const ROWS = 4;

interface DeclineFormProps extends Declining {
  /** When it is for, in the studio. */
  when: string;
  /** Told whether the answer is on its way, when the dialog must not be left. */
  onBusy: (isBusy: boolean) => void;
}

/** What the decline dialog holds: it asks first, and takes a message to the client. */
function DeclineForm({ when, onBusy, ...declining }: DeclineFormProps): ReactElement {
  const { request, close } = declining;
  const { draft, change, errors, fieldsRef, formError, isPending, submit } = useDeclineForm(declining);
  useEffect(() => {
    onBusy(isPending);
    return () => {
      onBusy(false);
    };
  }, [isPending, onBusy]);
  const setMessage = useSetField(change, "message");
  return (
    <form noValidate onSubmit={submit} className="flex flex-col gap-4">
      <p className="text-base wrap-anywhere text-muted-foreground">
        {m.request_decline_body({ name: personOf(request), when })}
      </p>
      <div ref={fieldsRef}>
        <TextArea
          label={m.request_decline_message()}
          description={request.contactByHand ? m.request_decline_message_hand() : m.request_decline_message_mail()}
          rows={ROWS}
          value={draft.message}
          onChange={setMessage}
          error={errors.message}
        />
      </div>
      {formError === undefined ? undefined : <ErrorNote>{formError}</ErrorNote>}
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close} isDisabled={isPending}>
          {m.session_cancel_back()}
        </Button>
        <Button type="submit" variant="primary" isPending={isPending}>
          {m.request_decline_submit()}
        </Button>
      </div>
    </form>
  );
}

export type { DeclineFormProps };
export { DeclineForm };
