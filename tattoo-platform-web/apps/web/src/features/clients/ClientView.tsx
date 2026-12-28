import type { ReactElement } from "react";
import { useEffect, useRef } from "react";

import { ConsentPanel } from "@/features/consent/ConsentPanel.tsx";
import { ClientInsights } from "@/features/insights/ClientInsights.tsx";
import { ClientActivity } from "@/features/vip/ClientActivity.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { ArtistList, AssignArtists } from "./AssignArtists.tsx";
import { ClientTitle, Facts } from "./ClientFacts.tsx";
import { ClientPrivacy } from "./ClientPrivacy.tsx";
import type { ClientDetail, MemberRole } from "./clientQueries.ts";

const SECTION_TITLE = "text-xl font-semibold";

interface ClientViewProps {
  client: ClientDetail;
  studioSlug: string;
  /** The caller's role in the active studio, from `/me`. A guest gets no assign control. */
  role: MemberRole | undefined;
  onSessionLost?: (() => void) | undefined;
  onEdit: () => void;
  /** Back from the form: "Editar" takes focus, so it is not lost with the button that was pressed. */
  focusEdit: boolean;
}

/** Owners, artists and assistants; a guest (or a role not known yet) sees no score. */
function isStaff(role: MemberRole | undefined): boolean {
  return role !== undefined && role !== "guest";
}

/**
 * The client page in view mode: facts, artists, consent, for staff the interest and the personal link,
 * then the VIP sections, and for the owner the export and the deletion of the client's data.
 */
function ClientView({ client, onEdit, focusEdit, role, studioSlug, onSessionLost }: ClientViewProps): ReactElement {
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
      <ConsentPanel studioSlug={studioSlug} clientId={client.id} />
      {isStaff(role) ? <ClientInsights studioSlug={studioSlug} clientId={client.id} /> : undefined}
      <ClientActivity studioSlug={studioSlug} clientId={client.id} showScore={isStaff(role)} />
      {role === "owner" ? <ClientPrivacy clientId={client.id} name={client.name} /> : undefined}
    </>
  );
}

export type { ClientViewProps };
export { ClientView };
