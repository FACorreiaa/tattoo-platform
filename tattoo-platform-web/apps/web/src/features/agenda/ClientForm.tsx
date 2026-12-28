import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { AgendaFailed } from "./AgendaFailed.tsx";
import { FormFacts } from "./FormFacts.tsx";
import { isRequest } from "./sessionActions.ts";
import { clientFormQuery } from "./sessionQueries.ts";
import { useHasStarted } from "./useHasStarted.ts";
import type { OneSession } from "./useSession.ts";

const TITLE_ID = "client-form";

interface ClientFormProps extends OneSession {
  studioSlug: string;
}

/** The form the client sent before a session. A request has none; one never sent is only news before the session. */
function ClientForm({ studioSlug, session, agenda }: ClientFormProps): ReactElement | undefined {
  const { data, error, refetch } = useQuery({
    ...clientFormQuery(studioSlug, session.id),
    enabled: !isRequest(session),
  });
  const hasStarted = useHasStarted(session.startsAt);
  const form = data?.form;
  const isMissing = data !== undefined && form === undefined && session.status === "confirmed" && !hasStarted;
  if (form === undefined && !isMissing && error === null) {
    return undefined;
  }
  return (
    <section aria-labelledby={TITLE_ID} className="flex flex-col gap-4">
      <h2 id={TITLE_ID} className="text-xl font-semibold">
        {m.session_form_title()}
      </h2>
      {form === undefined ? undefined : <FormFacts form={form} agenda={agenda} />}
      {isMissing ? <p className="text-base text-muted-foreground">{m.session_form_none()}</p> : undefined}
      {data === undefined && error !== null ? (
        <AgendaFailed error={error} failed={m.session_form_failed} refetch={refetch} />
      ) : undefined}
    </section>
  );
}

export { ClientForm };
