import { useQuery } from "@tanstack/react-query";
import type { components } from "@tp/api-client";
import type { ReactElement } from "react";
import { useCallback, useEffect } from "react";

import { apiClient } from "@/lib/api.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

type Client = components["schemas"]["Client"];
type ClientPage = components["schemas"]["ClientList"];

/** Thrown when the session or its studio went away mid-visit (401, or 403 `no_active_studio`). */
class SessionChangedError extends Error {
  public override name = "SessionChangedError";
}

const UNAUTHORIZED = 401;
const FORBIDDEN = 403;
/** Skeleton name widths, so the placeholder rows look like names of different lengths. */
const SKELETON_WIDTHS = ["w-40", "w-56", "w-48", "w-36", "w-52", "w-44"] as const;

async function fetchClients(): Promise<ClientPage> {
  const { data, response } = await apiClient.GET("/clients");
  if (response.status === UNAUTHORIZED || response.status === FORBIDDEN) {
    throw new SessionChangedError(`GET /clients answered ${response.status}`);
  }
  if (data === undefined) {
    throw new Error(`GET /clients answered ${response.status}`);
  }
  return data;
}

/** Rows shaped like the real ones, in `surface-raised`, pulsing only when motion is welcome. */
function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-line">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} data-testid="client-skeleton" className="flex min-h-14 flex-col justify-center gap-2 py-3">
            <span className={`h-4 rounded-sm bg-surface-raised motion-safe:animate-pulse ${width}`} />
            <span className="h-3 w-32 rounded-sm bg-surface-raised motion-safe:animate-pulse" />
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * A row: the name in `fg`; email and Instagram, when known, in `fg-muted`. At least 56 px tall. On a
 * phone the facts sit under the name; from `md` up the three line up in columns, so the eye does not
 * cross the whole page from a name to its email.
 */
function ClientRow({ client }: { client: Client }): ReactElement {
  return (
    <li
      data-testid="client-row"
      className="flex min-h-14 flex-col justify-center gap-1 py-3 md:grid md:grid-cols-3 md:items-center md:gap-6"
    >
      <span className="text-base break-words text-fg">{client.name}</span>
      <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-fg-muted md:contents">
        <span className="break-all">{client.email}</span>
        <span className="break-all">{client.instagramHandle}</span>
      </span>
    </li>
  );
}

function Rows({ page }: { page: ClientPage }): ReactElement {
  if (page.items.length === 0) {
    return <p className="max-w-(--container-prose) text-base text-fg-muted">{m.clients_empty()}</p>;
  }
  return (
    <ul className="divide-y divide-line border-y border-line">
      {page.items.map((client) => (
        <ClientRow key={client.id} client={client} />
      ))}
    </ul>
  );
}

interface ClientListProps {
  /** Part of the cache key, so switching studio never shows the previous studio's list. */
  studioSlug: string;
  /** Called when the session or its active studio went away mid-visit, so the console can recheck. */
  onSessionLost?: (() => void) | undefined;
}

/**
 * The active studio's clients: a title, the total and one row per client. Skeleton rows while
 * loading, one sentence when there are none.
 */
function ClientList({ studioSlug, onSessionLost }: ClientListProps): ReactElement {
  const clients = useQuery({ queryKey: ["clients", studioSlug], queryFn: fetchClients });
  const { refetch } = clients;
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  const lost = clients.error instanceof SessionChangedError;
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  return (
    <section aria-labelledby="clients-title" className="flex flex-col gap-8">
      <div className="flex flex-col gap-2">
        <h1 id="clients-title" className="font-display text-2xl font-medium tracking-display">
          {m.clients_title()}
        </h1>
        {clients.isSuccess ? (
          <p className="text-sm text-fg-muted tabular-nums">
            {m.clients_total({ count: new Intl.NumberFormat(getLocale()).format(clients.data.total) })}
          </p>
        ) : undefined}
      </div>
      {clients.isPending ? <SkeletonRows /> : undefined}
      {clients.isError ? (
        <div className="flex flex-col items-start gap-4">
          <ErrorNote>{m.clients_failed()}</ErrorNote>
          <Button variant="ghost" onPress={retry}>
            {m.common_retry()}
          </Button>
        </div>
      ) : undefined}
      {clients.isSuccess ? <Rows page={clients.data} /> : undefined}
    </section>
  );
}

export type { ClientListProps };
export { ClientList };
