import type { ReactElement } from "react";

import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { useDocumentTitle } from "@/lib/useDocumentTitle.ts";
import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { PAGE_HEADING_ID } from "./focusAfter.ts";
import { StyleLists } from "./StyleLists.tsx";

/**
 * `/app/styles`, "Etiquetas": the studio's tag groups and their values, which tag the portfolio and say
 * what a client looks at. The owner adds, renames, reorders, archives, restores and moves values between
 * post groups; artists and assistants read the same lists (the API lets members list and only the owner
 * write). A guest who opens it directly (the nav never offers it) is
 * told it is not theirs, and nothing is asked of the API.
 */
function StylesPage(): ReactElement {
  const session = useActiveSession();
  const { studio } = session;
  const { role } = standing(session);
  useDocumentTitle(`${m.styles_title()} · ${studio.name}`);
  const isOwner = role === "owner";
  return (
    <section aria-labelledby={PAGE_HEADING_ID} className="flex flex-col gap-8">
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h1 id={PAGE_HEADING_ID} tabIndex={-1} className={CONSOLE_TITLE}>
          {m.styles_title()}
        </h1>
        {role === "guest" || role === undefined ? (
          <p className="text-base text-muted-foreground">{m.forbidden_for_guest()}</p>
        ) : (
          <p className="text-base text-muted-foreground">{isOwner ? m.styles_lead() : m.styles_read_only()}</p>
        )}
      </div>
      {role === "guest" || role === undefined ? undefined : <StyleLists studioSlug={studio.slug} canEdit={isOwner} />}
    </section>
  );
}

export { StylesPage };
