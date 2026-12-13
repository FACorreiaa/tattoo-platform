import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect, useRef, useState } from "react";

import { ClientActivity } from "@/features/vip/ClientActivity.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { ArtistList, AssignArtists } from "./AssignArtists.tsx";
import { BackLink, ClientTitle, Facts } from "./ClientFacts.tsx";
import { ClientForm } from "./ClientForm.tsx";
import type { ClientDetail as Detail, MemberRole } from "./clientQueries.ts";
import { clientQuery, failureMessage, isRefusal, isSessionLost, isStudioSwitch } from "./clientQueries.ts";

const SECTION_TITLE = "text-xl font-semibold";

interface ClientDetailProps {
  studioSlug: string;
  clientId: string;
  /** The caller's role in the active studio, from `/me`. A guest gets no assign control. */
  role: MemberRole | undefined;
  onSessionLost?: (() => void) | undefined;
}

interface ViewProps extends Omit<ClientDetailProps, "clientId"> {
  client: Detail;
  onEdit: () => void;
  /** Back from the form: "Editar" takes focus, so it is not lost with the button that was pressed. */
  focusEdit: boolean;
}

/** Owners, artists and assistants; a guest (or a role not known yet) sees no score. */
function isStaff(role: MemberRole | undefined): boolean {
  return role !== undefined && role !== "guest";
}

function ClientView({ client, onEdit, focusEdit, role, studioSlug, onSessionLost }: ViewProps): ReactElement {
  const editButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (focusEdit) {
      editButton.current?.focus();
    }
  }, [focusEdit]);
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <ClientTitle client={client} />
        <Button ref={editButton} variant="ghost" onPress={onEdit}>
          {m.client_edit()}
        </Button>
      </div>
      <Facts client={client} />
      <section aria-labelledby="client-artists" className="flex flex-col gap-4">
        <h2 id="client-artists" className={SECTION_TITLE}>
          {m.client_artists_title()}
        </h2>
        {role === "guest" ? (
          <ArtistList artists={client.artists} />
        ) : (
          <AssignArtists
            studioSlug={studioSlug}
            clientId={client.id}
            artists={client.artists}
            onSessionLost={onSessionLost}
          />
        )}
      </section>
      <ClientActivity studioSlug={studioSlug} clientId={client.id} showScore={isStaff(role)} />
    </>
  );
}

function Loading(): ReactElement {
  return (
    <div aria-busy="true" className="flex flex-col gap-6">
      <output className="sr-only">{m.common_loading()}</output>
      <span aria-hidden="true" className="h-8 w-56 rounded-sm bg-surface-raised motion-safe:animate-pulse" />
      <span aria-hidden="true" className="h-40 w-full rounded-sm bg-surface-raised motion-safe:animate-pulse" />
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
  const lost = isSessionLost(client.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  return (
    <article className="flex flex-col gap-8">
      <BackLink />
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
