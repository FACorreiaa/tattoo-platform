import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { useActiveSession } from "@/features/session/activeSession.ts";
import { useRecheckSession } from "@/features/session/useMe.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { BackLink } from "./ClientFacts.tsx";
import { ClientForm } from "./ClientForm.tsx";

/** `/app/clients/new`: the client form; once created, the new client's page. */
function NewClientPage(): ReactElement {
  const { studio } = useActiveSession();
  useDocumentTitle(`${m.clients_new()} · ${studio.name}`);
  const navigate = useNavigate();
  const saved = useCallback(
    (client: { id: string }) => {
      void navigate({ to: "/app/clients/$clientId", params: { clientId: client.id } });
    },
    [navigate],
  );
  const cancel = useCallback(() => {
    void navigate({ to: "/app/clients" });
  }, [navigate]);
  return (
    <section aria-labelledby="new-client-title" className="flex flex-col gap-8">
      <BackLink />
      <h1 id="new-client-title" className={CONSOLE_TITLE}>
        {m.clients_new()}
      </h1>
      <ClientForm studioSlug={studio.slug} onSaved={saved} onCancel={cancel} onSessionLost={useRecheckSession()} />
    </section>
  );
}

export { NewClientPage };
