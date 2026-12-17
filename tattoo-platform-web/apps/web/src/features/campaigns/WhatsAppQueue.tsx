import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, RefObject } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { formatNumber } from "@/features/vip/vipFormat.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { CampaignMessage, MessageStatus } from "./campaignQueries.ts";
import { campaignsKey, markMessage, markRefusal, movedOn, phoneOf, queueQuery } from "./campaignQueries.ts";
import { LoadState } from "./LoadState.tsx";

const HEADING = "text-xl font-semibold break-words";

interface CardProps {
  message: CampaignMessage;
  studioSlug: string;
  /** The card's heading, which takes focus when the card replaces the one before it. */
  headingRef: RefObject<HTMLHeadingElement | null>;
  onHandled: (messageId: string) => void;
}

/**
 * One message: who it is for, their number and the text, then "Abrir no WhatsApp" (the one primary
 * action), "Marcar como enviada" and "Saltar", in that order. A 409 `message_not_queued` (someone else
 * handled it) or a 404 `message_not_found` (it is gone) moves the queue on; a 409 `consent_withdrawn`
 * keeps the card, says why, and leaves "Saltar". While one mark is on its way the other action waits.
 */
function MessageCard({ message, studioSlug, headingRef, onHandled }: CardProps): ReactElement {
  const queryClient = useQueryClient();
  const mark = useMutation({
    mutationFn: (status: MessageStatus) => markMessage(message.id, status),
    onSettled: (_data, error) => {
      if (error === null || movedOn(error)) {
        void queryClient.invalidateQueries({ queryKey: campaignsKey(studioSlug) });
        onHandled(message.id);
      }
    },
  });
  const { mutate } = mark;
  const flight = useSingleFlight();
  const sent = useCallback(() => {
    if (flight.begin()) {
      mutate("sent", { onSettled: flight.end });
    }
  }, [flight, mutate]);
  const skip = useCallback(() => {
    if (flight.begin()) {
      mutate("skipped", { onSettled: flight.end });
    }
  }, [flight, mutate]);
  const phone = phoneOf(message.waLink);
  const refused = markRefusal(mark.error);
  return (
    <article aria-labelledby={`message-${message.id}`} className="flex flex-col gap-4 border-y border-border py-6">
      <div className="flex flex-col gap-1">
        <h2 id={`message-${message.id}`} ref={headingRef} tabIndex={-1} className={HEADING}>
          {message.clientName}
        </h2>
        {phone === undefined ? undefined : <p className="text-base text-muted-foreground tabular-nums">{phone}</p>}
      </div>
      <p className="text-base break-words whitespace-pre-wrap">{message.body}</p>
      {refused === undefined ? undefined : <ErrorNote>{refused}</ErrorNote>}
      <div className="flex flex-wrap gap-3">
        <a href={message.waLink} target="_blank" rel="noopener noreferrer" className={linkButtonStyles("primary")}>
          {m.queue_open_whatsapp()}
        </a>
        <Button
          variant="ghost"
          isPending={mark.isPending && mark.variables === "sent"}
          isDisabled={mark.isPending && mark.variables !== "sent"}
          onPress={sent}
        >
          {m.queue_mark_sent()}
        </Button>
        <Button
          variant="ghost"
          isPending={mark.isPending && mark.variables === "skipped"}
          isDisabled={mark.isPending && mark.variables !== "skipped"}
          onPress={skip}
        >
          {m.queue_skip()}
        </Button>
      </div>
    </article>
  );
}

function Done({ headingRef }: { headingRef: RefObject<HTMLHeadingElement | null> }): ReactElement {
  return (
    <div className="flex flex-col gap-2 border-y border-border py-6">
      <h2 ref={headingRef} tabIndex={-1} className={HEADING}>
        {m.queue_done()}
      </h2>
      <p className="text-base text-muted-foreground">{m.queue_done_body()}</p>
    </div>
  );
}

interface WhatsAppQueueProps {
  studioSlug: string;
  campaignId: string;
}

/**
 * A WhatsApp campaign's queue, one card at a time, with "{i} de {n}". The queue is read once when the
 * page opens; each card handled is set aside here, so the next one never jumps. Focus moves to the next
 * card's heading, and at the end to "Fila concluída", but not on the first card.
 */
function WhatsAppQueue({ studioSlug, campaignId }: WhatsAppQueueProps): ReactElement {
  const queue = useQuery(queueQuery(studioSlug, campaignId));
  const [handled, setHandled] = useState<ReadonlySet<string>>(() => new Set());
  const heading = useRef<HTMLHeadingElement>(null);
  const done = handled.size;
  useEffect(() => {
    if (done > 0) {
      heading.current?.focus();
    }
  }, [done]);
  const onHandled = useCallback((messageId: string) => {
    setHandled((current) => new Set([...current, messageId]));
  }, []);
  if (queue.isPending || queue.isError) {
    return <LoadState isPending={queue.isPending} error={queue.error} failed={m.queue_failed} />;
  }
  const items = queue.data;
  if (items.length === 0) {
    return <p className="text-base text-muted-foreground">{m.queue_empty()}</p>;
  }
  const current = items.find(({ id }) => !handled.has(id));
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-4">
      {current === undefined ? undefined : (
        <p className="text-sm text-muted-foreground tabular-nums">
          {m.queue_progress({ index: formatNumber(handled.size + 1), total: formatNumber(items.length) })}
        </p>
      )}
      {current === undefined ? (
        <Done headingRef={heading} />
      ) : (
        <MessageCard
          key={current.id}
          message={current}
          studioSlug={studioSlug}
          headingRef={heading}
          onHandled={onHandled}
        />
      )}
    </div>
  );
}

export type { WhatsAppQueueProps };
export { WhatsAppQueue };
