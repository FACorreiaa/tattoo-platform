import type { ReactElement, RefCallback } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { PreparedMessage } from "./PreparedMessage.tsx";
import type { Reminder } from "./reminderQueries.ts";
import { contactText } from "./requestText.ts";
import { whenText } from "./sessionText.ts";
import type { ReminderCardWork } from "./useReminderCard.ts";
import { useReminderCard } from "./useReminderCard.ts";

const KINDS: Readonly<Record<Reminder["kind"], () => string>> = {
  h48: () => m.reminder_h48(),
  h24: () => m.reminder_h24(),
  aftercare: () => m.policy_aftercare(),
  expired: () => m.reminder_expired(),
};

interface ReminderCardProps extends ReminderCardWork {
  reminder: Reminder;
  studioSlug: string;
  timeZone: string;
  /** The day it is in the studio. */
  today: string;
  /** The card's heading, which takes the focus when the card takes another's place. */
  headingRef: RefCallback<HTMLElement>;
  /** The note that is read with the heading, when there is one. */
  noteId: string | undefined;
}

/**
 * One reminder, or a request that expired: whose it is, what and when, then its message. The message has a private link, minted when it is asked
 * for, so it waits for a press; "Enviado" is there once there is something to send, and "Saltar" always.
 */
function ReminderCard(props: ReminderCardProps): ReactElement {
  const { reminder, studioSlug, timeZone, today, headingRef, noteId } = props;
  const { id, clientName, kind, serviceName } = reminder;
  const contact = contactText({ contact: { ...reminder, name: clientName } });
  const { take, pending, message, failure } = useReminderCard(studioSlug, reminder, props);
  const prepare = useCallback(() => {
    take("prepare");
  }, [take]);
  const sent = useCallback(() => {
    take("done");
  }, [take]);
  const skip = useCallback(() => {
    take("skipped");
  }, [take]);
  const headingId = `reminder-${id}`;
  const isBusy = pending !== undefined;
  return (
    <article aria-labelledby={headingId} className="flex flex-col gap-4 border-y border-border py-6">
      <div className="flex flex-col gap-1 wrap-anywhere">
        <h3 id={headingId} ref={headingRef} tabIndex={-1} aria-describedby={noteId} className="text-lg font-semibold">
          {clientName}
        </h3>
        <p className="text-base font-medium">{KINDS[kind]()}</p>
        <p className="text-base text-muted-foreground">
          {[serviceName, whenText(reminder, timeZone, today)].join(" · ")}
        </p>
        {contact === undefined ? undefined : <p className="text-base text-muted-foreground tabular-nums">{contact}</p>}
      </div>
      {message === undefined ? undefined : <PreparedMessage message={message} variant="ghost" />}
      {failure === undefined ? undefined : <ErrorNote>{failure}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        {message === undefined ? (
          <Button
            className="max-w-full shrink py-1 whitespace-normal"
            isPending={pending === "prepare"}
            isDisabled={isBusy && pending !== "prepare"}
            onPress={prepare}
          >
            {m.session_message_prepare()}
          </Button>
        ) : (
          <Button isPending={pending === "done"} isDisabled={isBusy && pending !== "done"} onPress={sent}>
            {m.reminder_sent()}
          </Button>
        )}
        <Button isPending={pending === "skipped"} isDisabled={isBusy && pending !== "skipped"} onPress={skip}>
          {m.queue_skip()}
        </Button>
      </div>
    </article>
  );
}

export { ReminderCard };
