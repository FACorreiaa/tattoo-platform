import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { BackLink, ClientTitle } from "./ClientFacts.tsx";
import { ClientForm } from "./ClientForm.tsx";
import type { MemberRole } from "./clientQueries.ts";
import { clientQuery, failureMessage, isRefusal, isSessionLost, isStudioSwitch } from "./clientQueries.ts";
import { ClientView } from "./ClientView.tsx";
import { forgetMatched, matchedNoteFor } from "./matchedNote.ts";

interface ClientDetailProps {
  studioSlug: string;
  clientId: string;
  /** The caller's role in the active studio, from `/me`. A guest gets no assign control. */
  role: MemberRole | undefined;
  onSessionLost?: (() => void) | undefined;
}

function Loading(): ReactElement {
  return (
    <div aria-busy="true" className="flex flex-col gap-6">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="h-8 w-56 rounded-sm bg-muted motion-safe:animate-pulse" />
      <span aria-hidden="true" className="h-40 w-full rounded-sm bg-muted motion-safe:animate-pulse" />
    </div>
  );
}

function Failed({ error, onRetry }: { error: unknown; onRetry: () => void }): ReactElement {
  return (
    <div className="flex flex-col items-start gap-4">
      <ErrorNote>{failureMessage(error, () => m.client_failed())}</ErrorNote>
      {isRefusal(error) ? undefined : (
        <Button variant="ghost" onPress={onRetry}>
          {m.common_retry()}
        </Button>
      )}
    </div>
  );
}

/**
 * View mode and edit mode. The form refreshes the cache itself once saved. `returned` is true once the
 * form has closed, so the view puts focus back on "Editar"; the first view of the page takes no focus.
 */
function useEditing(): { editing: boolean; returned: boolean; edit: () => void; stop: () => void } {
  const [mode, setMode] = useState<"view" | "edit" | "returned">("view");
  const edit = useCallback(() => {
    setMode("edit");
  }, []);
  const stop = useCallback(() => {
    setMode("returned");
  }, []);
  return { editing: mode === "edit", returned: mode === "returned", edit, stop };
}

/** Whether a request was just linked to this client, whom the studio had already. True for this visit alone. */
function useMatchedNote(clientId: string): boolean {
  const wasMatched = useMemo(() => matchedNoteFor(clientId), [clientId]);
  useEffect(forgetMatched, []);
  return wasMatched;
}

/**
 * One client: contact, source, referrer and assigned artists, with "edit" switching the page to the
 * same form that creates clients. A refusal is said in words; only a lost session rechecks `/me`.
 */
function ClientDetail(props: ClientDetailProps): ReactElement {
  const { studioSlug, clientId, role, onSessionLost } = props;
  const client = useQuery(clientQuery(studioSlug, clientId));
  const { refetch } = client;
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  const { editing, returned, edit, stop } = useEditing();
  const wasMatched = useMatchedNote(clientId);
  const lost = isSessionLost(client.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  return (
    <article className="flex flex-col gap-8">
      <BackLink />
      {wasMatched ? <output className="text-base text-foreground">{m.inbox_client_matched()}</output> : undefined}
      {client.isPending ? <Loading /> : undefined}
      {/* A studio switched in another tab is said once, by the console's notice; /me is rechecked. */}
      {client.isError && !isStudioSwitch(client.error) ? <Failed error={client.error} onRetry={retry} /> : undefined}
      {client.isSuccess && editing ? (
        <>
          <ClientTitle client={client.data} />
          <ClientForm
            focusOnOpen
            studioSlug={studioSlug}
            client={client.data}
            onSaved={stop}
            onCancel={stop}
            onSessionLost={onSessionLost}
          />
        </>
      ) : undefined}
      {client.isSuccess && !editing ? (
        <ClientView
          client={client.data}
          onEdit={edit}
          focusEdit={returned}
          role={role}
          studioSlug={studioSlug}
          onSessionLost={onSessionLost}
        />
      ) : undefined}
    </article>
  );
}

export type { ClientDetailProps };
export { ClientDetail };
