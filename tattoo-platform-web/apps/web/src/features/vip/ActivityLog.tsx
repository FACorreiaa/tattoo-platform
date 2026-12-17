import type { UseMutationResult } from "@tanstack/react-query";
import { useMutation, useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { cn } from "@/lib/cn.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { formatDay, formatEuros } from "./vipFormat.ts";
import type { ClientEvent } from "./vipQueries.ts";
import { eventsQuery, KIND_LABELS, useRefreshAfterWrite, vipFailureMessage, voidEvent } from "./vipQueries.ts";

interface EventRowProps {
  event: ClientEvent;
  /** Voids the event; resolves once the API has answered, refused or not. */
  onVoid: (eventId: string) => Promise<void>;
}

/** The void, asked twice: "Anular", then "Confirmar anulação" or "Cancelar" in place. A void cannot be undone. */
function VoidControl({ event, onVoid }: EventRowProps): ReactElement {
  const [asking, setAsking] = useState(false);
  const [pending, setPending] = useState(false);
  const ask = useCallback(() => {
    setAsking(true);
  }, []);
  const cancel = useCallback(() => {
    setAsking(false);
  }, []);
  const settle = useCallback(async () => {
    setPending(true);
    // `onVoid` never rejects: a refusal is said by the log.
    await onVoid(event.id);
    setPending(false);
    setAsking(false);
  }, [event.id, onVoid]);
  const confirm = useCallback(() => {
    void settle();
  }, [settle]);
  if (!asking) {
    const label = m.activity_void_named({ kind: KIND_LABELS[event.kind](), date: formatDay(event.occurredAt) });
    return (
      <Button variant="ghost" aria-label={label} onPress={ask} className="self-start">
        {m.activity_void()}
      </Button>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm text-muted-foreground">{m.activity_void_question()}</p>
      <div className="flex flex-wrap gap-2">
        <Button variant="ghost" isPending={pending} onPress={confirm}>
          {m.activity_void_confirm()}
        </Button>
        <Button variant="ghost" onPress={cancel}>
          {m.common_cancel()}
        </Button>
      </div>
    </div>
  );
}

/** One event: kind, amount when it has one, day and note. A voided one is struck through and says so. */
function EventRow({ event, onVoid }: EventRowProps): ReactElement {
  return (
    <li data-testid="event-row" className="flex min-h-14 flex-col gap-3 py-3 sm:flex-row sm:items-start">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span
            className={cn(
              "flex flex-wrap gap-x-3 text-base text-foreground",
              event.voided && "text-subtle-foreground line-through",
            )}
          >
            <span>{KIND_LABELS[event.kind]()}</span>
            {event.valueCents > 0 ? <span className="tabular-nums">{formatEuros(event.valueCents)}</span> : undefined}
          </span>
          {event.voided ? <Badge>{m.activity_voided()}</Badge> : undefined}
        </div>
        <span className="text-sm text-muted-foreground tabular-nums">{formatDay(event.occurredAt)}</span>
        {event.note === undefined ? undefined : (
          <p className="text-sm break-words text-muted-foreground">{event.note}</p>
        )}
      </div>
      {event.voided ? undefined : <VoidControl event={event} onVoid={onVoid} />}
    </li>
  );
}

function useVoid(studioSlug: string, clientId: string): UseMutationResult<undefined, Error, string> {
  const refresh = useRefreshAfterWrite(studioSlug);
  return useMutation({
    mutationFn: (eventId) => voidEvent(clientId, eventId),
    onSuccess: refresh,
    // Already voided elsewhere: show the ledger as it now stands.
    onError: refresh,
  });
}

interface ActivityLogProps {
  studioSlug: string;
  clientId: string;
}

/**
 * The client's ledger, newest first. Any member sees it and may void; the API lets a guest void only
 * what they recorded and answers anything else with `event_not_found`, said here in words.
 */
function ActivityLog({ studioSlug, clientId }: ActivityLogProps): ReactElement | undefined {
  const events = useQuery(eventsQuery(studioSlug, clientId));
  const voiding = useVoid(studioSlug, clientId);
  const { mutateAsync, reset } = voiding;
  const onVoid = useCallback(
    async (eventId: string) => {
      reset();
      await mutateAsync(eventId).catch(() => undefined);
    },
    [mutateAsync, reset],
  );
  if (events.isPending) {
    return (
      <div aria-busy="true">
        <output className="sr-only">{m.common_loading()}</output>
        <span aria-hidden="true" className="block h-14 w-full rounded-sm bg-muted motion-safe:animate-pulse" />
      </div>
    );
  }
  if (events.isError) {
    return isStudioSwitch(events.error) ? undefined : (
      <ErrorNote>{vipFailureMessage(events.error, () => m.activity_failed())}</ErrorNote>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      {voiding.error === null || isStudioSwitch(voiding.error) ? undefined : (
        <ErrorNote>{vipFailureMessage(voiding.error, () => m.activity_void_failed())}</ErrorNote>
      )}
      {events.data.items.length === 0 ? (
        <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.activity_empty()}</p>
      ) : (
        <ul className="divide-y divide-border border-y border-border">
          {events.data.items.map((event) => (
            <EventRow key={event.id} event={event} onVoid={onVoid} />
          ))}
        </ul>
      )}
    </div>
  );
}

export type { ActivityLogProps };
export { ActivityLog };
