import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { TierBadge } from "@/features/vip/TierBadge.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { TextField } from "@/ui/TextField.tsx";

import { ClientListHeader } from "./ClientListHeader.tsx";
import type { Client, ClientPage } from "./clientQueries.ts";
import { atHandle, clientsQuery, failureMessage, isRefusal, isSessionLost, isStudioSwitch } from "./clientQueries.ts";

/** Skeleton name widths, so the placeholder rows look like names of different lengths. */
const SKELETON_WIDTHS = ["w-40", "w-56", "w-48", "w-36", "w-52", "w-44"] as const;
/** How long the search waits after the last keystroke before it asks (and before it changes the address). */
const SEARCH_DELAY_MS = 250;

/** Rows shaped like the real ones, in `muted`, pulsing only when motion is welcome. */
function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-border">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} data-testid="client-skeleton" className="flex min-h-14 flex-col justify-center gap-2 py-3">
            <span className={`h-4 rounded-sm bg-muted motion-safe:animate-pulse ${width}`} />
            <span className="h-3 w-32 rounded-sm bg-muted motion-safe:animate-pulse" />
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * A row: the whole row is the link to the client. The name in `foreground`; email and Instagram (with its @),
 * when known, in `muted-foreground`; the tier badge at the trailing edge. At least 56 px tall. On a phone the
 * facts sit under the name; from `md` up the three line up in columns, so the eye does not cross the
 * whole page from a name to its email.
 */
function ClientRow({ client }: { client: Client }): ReactElement {
  const params = useMemo(() => ({ clientId: client.id }), [client.id]);
  return (
    <li data-testid="client-row">
      <Link
        to="/app/clients/$clientId"
        params={params}
        className="-mx-3 flex min-h-14 items-center gap-4 rounded-md px-3 py-3 transition-colors duration-fast ease-out hover:bg-card"
      >
        <span className="flex min-w-0 flex-1 flex-col justify-center gap-1 md:grid md:grid-cols-3 md:items-center md:gap-6">
          <span className="text-base break-words text-foreground">{client.name}</span>
          <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground md:contents">
            {client.email === undefined ? undefined : <span className="break-all">{client.email}</span>}
            {client.instagramHandle === undefined ? undefined : (
              <span className="break-all">{atHandle(client.instagramHandle)}</span>
            )}
          </span>
        </span>
        <TierBadge tier={client.tier} className="shrink-0" />
      </Link>
    </li>
  );
}

function Rows({ page, query }: { page: ClientPage; query: string }): ReactElement {
  if (page.items.length === 0) {
    return (
      <p className="max-w-(--container-prose) text-base text-muted-foreground">
        {query.trim() === "" ? m.clients_empty() : m.clients_no_match({ query: query.trim() })}
      </p>
    );
  }
  return (
    <ul className="divide-y divide-border border-y border-border">
      {page.items.map((client) => (
        <ClientRow key={client.id} client={client} />
      ))}
    </ul>
  );
}

/**
 * The search text: shown at once as it is typed, and written to `?q=` (which the list reads) only once
 * typing has stopped for 250 ms. Going back to an older `?q=` puts that text back in the field.
 */
function useSearchText(): { query: string; text: string; type: (value: string) => void } {
  // oxlint-disable-next-line eslint/id-length -- `q` is the address's own parameter: /app?q=ana
  const { q: query = "" } = useSearch({ strict: false });
  const navigate = useNavigate();
  const [text, setText] = useState(query);
  const [shown, setShown] = useState(query);
  if (query !== shown) {
    setShown(query);
    setText(query);
  }
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(
    () => () => {
      clearTimeout(timer.current);
    },
    [],
  );
  const type = useCallback(
    (value: string) => {
      setText(value);
      clearTimeout(timer.current);
      timer.current = setTimeout(() => {
        const blank = value.trim() === "";
        // The address will say this: taking it in must not overwrite what was typed since.
        setShown(blank ? "" : value);
        // oxlint-disable-next-line eslint/id-length -- as above
        const search = blank ? {} : { q: value };
        void navigate({ to: ".", search, replace: true });
      }, SEARCH_DELAY_MS);
    },
    [navigate],
  );
  return { query, text, type };
}

interface ClientListProps {
  /** Part of the cache key, so switching studio never shows the previous studio's list. */
  studioSlug: string;
  /** Called when the session or its active studio went away mid-visit, so the console can recheck. */
  onSessionLost?: (() => void) | undefined;
  /** A section of another page (the home): see `ClientListHeader`. The list's own page leaves it out. */
  section?: boolean | undefined;
}

/**
 * The active studio's clients: a title, the total, "new client", a search and one row per client.
 * Skeleton rows while loading, one sentence when there are none. While a new search loads, the last
 * answer stays on screen rather than flashing back to the skeleton.
 */
function ClientList({ studioSlug, onSessionLost, section = false }: ClientListProps): ReactElement {
  const { query, text, type } = useSearchText();
  const clients = useQuery({ ...clientsQuery(studioSlug, query), placeholderData: keepPreviousData });
  const { refetch } = clients;
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  const lost = isSessionLost(clients.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  return (
    <section aria-labelledby="clients-title" className="flex flex-col gap-8">
      <ClientListHeader total={clients.data?.total} section={section} />
      <TextField
        type="search"
        label={m.clients_search_label()}
        description={m.clients_search_description()}
        autoComplete="off"
        value={text}
        onChange={type}
        className="max-w-(--container-prose)"
      />
      {clients.isPending ? <SkeletonRows /> : undefined}
      {/* A studio switched in another tab is said once, by the console's notice; /me is rechecked. */}
      {clients.isError && !isStudioSwitch(clients.error) ? (
        <div className="flex flex-col items-start gap-4">
          <ErrorNote>{failureMessage(clients.error, () => m.clients_failed())}</ErrorNote>
          {isRefusal(clients.error) ? undefined : (
            <Button variant="ghost" onPress={retry}>
              {m.common_retry()}
            </Button>
          )}
        </div>
      ) : undefined}
      {clients.isSuccess ? <Rows page={clients.data} query={query} /> : undefined}
    </section>
  );
}

export type { ClientListProps };
export { ClientList };
