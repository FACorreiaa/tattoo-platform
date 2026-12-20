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
import { campaignsKey, markMessage, markRefusal, movedOn, openMessage, queueQuery } from "./campaignQueries.ts";
import { LoadState } from "./LoadState.tsx";

const HEADING = "text-xl font-semibold break-words";

/** The tab `window.open` gave, or `null` when the browser blocked it. */
type OpenedTab = Window | null;

interface PersonalLink {
  /** Opens a tab at once, asks for the fresh link, and sends the tab there. */
  open: () => void;
  isPending: boolean;
  error: Error | null;
  /** The fresh link when the browser blocked the new tab: the member presses it as a plain link. */
  blockedLink: string | undefined;
}

/**
 * "Abrir no WhatsApp" for a message whose text uses `{page}`: its link is minted on the press, not stored.
 * The tab is opened inside the press itself, empty, and sent to the link once that arrives, because a
 * window opened after an `await` is a blocked popup on a phone. Any failure closes the tab again; a
 * message someone else handled, or that is gone, moves the queue on. Each call mints a link, so a
 * second press while one is on its way does nothing, and nothing is retried.
 */
function usePersonalLink(campaignId: string, messageId: string, onMovedOn: () => void): PersonalLink {
  const [blockedLink, setBlockedLink] = useState<string>();
  const flight = useSingleFlight();
  const { mutate, isPending, error } = useMutation({
    // The tab rides along as the variable, so the callbacks below reach it even after an unmount.
    mutationFn: (_tab: OpenedTab) => openMessage(campaignId, messageId),
    retry: false,
    onSuccess: (waLink, tab) => {
      if (tab === null) {
        setBlockedLink(waLink);
      } else {
        tab.location.replace(waLink);
      }
    },
    onError: (failure, tab) => {
      tab?.close();
      if (movedOn(failure)) {
        onMovedOn();
      }
    },
    onSettled: flight.end,
  });
  const open = useCallback(() => {
    if (!flight.begin()) {
      return;
    }
    // Not `noopener` in the features: `window.open` would then return null, with no tab to send on.
    const tab = globalThis.open("", "_blank");
    if (tab !== null) {
      // oxlint-disable-next-line unicorn/no-null -- the DOM's own value for "no opener"
      tab.opener = null;
    }
    mutate(tab);
  }, [flight, mutate]);
  return { open, isPending, error, blockedLink };
}

interface CardProps {
  message: CampaignMessage;
  studioSlug: string;
  campaignId: string;
  /** The card's heading, which takes focus when the card replaces the one before it. */
  headingRef: RefObject<HTMLHeadingElement | null>;
  onHandled: (messageId: string) => void;
}

/**
 * One message: who it is for, their number and the text, then "Abrir no WhatsApp" (the one primary
 * action), "Marcar como enviada" and "Saltar", in that order. A message with a stored `waLink` opens it
 * as a link; one without (its text uses `{page}`) asks for a fresh one on the press (`usePersonalLink`),
 * and the marks wait meanwhile. A 409 `message_not_queued` (someone else
 * handled it) or a 404 `message_not_found` (it is gone) moves the queue on; a 409 `consent_withdrawn`
 * keeps the card, says why, and leaves "Saltar". While one mark is on its way the other action waits.
 */
function MessageCard({ message, studioSlug, campaignId, headingRef, onHandled }: CardProps): ReactElement {
  const queryClient = useQueryClient();
  const movedOnAtOpen = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: campaignsKey(studioSlug) });
    onHandled(message.id);
  }, [queryClient, studioSlug, onHandled, message.id]);
  const link = usePersonalLink(campaignId, message.id, movedOnAtOpen);
  const { open: openFresh } = link;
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
  const refused = markRefusal(mark.error) ?? markRefusal(link.error, () => m.whatsapp_open_failed());
  const waLink = message.waLink === "" ? link.blockedLink : message.waLink;
  return (
    <article aria-labelledby={`message-${message.id}`} className="flex flex-col gap-4 border-y border-border py-6">
      <div className="flex flex-col gap-1">
        <h2 id={`message-${message.id}`} ref={headingRef} tabIndex={-1} className={HEADING}>
          {message.clientName}
        </h2>
        {message.phone === "" ? undefined : (
          <p className="text-base text-muted-foreground tabular-nums">{message.phone}</p>
        )}
      </div>
      <p className="text-base break-words whitespace-pre-wrap">{message.body}</p>
      {refused === undefined ? undefined : <ErrorNote>{refused}</ErrorNote>}
      {link.blockedLink === undefined ? undefined : (
        <output className="text-sm text-muted-foreground">{m.whatsapp_open_blocked()}</output>
      )}
      <div className="flex flex-wrap gap-3">
        {waLink === undefined ? (
          <Button variant="primary" isPending={link.isPending} isDisabled={mark.isPending} onPress={openFresh}>
            {m.queue_open_whatsapp()}
          </Button>
        ) : (
          <a href={waLink} target="_blank" rel="noopener noreferrer" className={linkButtonStyles("primary")}>
            {m.queue_open_whatsapp()}
          </a>
        )}
        <Button
          variant="ghost"
          isPending={mark.isPending && mark.variables === "sent"}
          isDisabled={link.isPending || (mark.isPending && mark.variables !== "sent")}
          onPress={sent}
        >
          {m.queue_mark_sent()}
        </Button>
        <Button
          variant="ghost"
          isPending={mark.isPending && mark.variables === "skipped"}
          isDisabled={link.isPending || (mark.isPending && mark.variables !== "skipped")}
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
          campaignId={campaignId}
          headingRef={heading}
          onHandled={onHandled}
        />
      )}
    </div>
  );
}

export type { WhatsAppQueueProps };
export { WhatsAppQueue };
