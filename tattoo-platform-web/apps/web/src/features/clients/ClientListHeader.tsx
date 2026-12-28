import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { ErasedClientNote } from "./ErasedClientNote.tsx";

interface ClientListHeaderProps {
  total: number | undefined;
  /**
   * The list is a section of another page (the home), which has its own title and primary action: the
   * title is a section title (`h2`, UI face at `text-xl`, weight 600) and "new client" a secondary button.
   */
  section?: boolean | undefined;
}

/** The client list's title, its total in the active locale, and "new client", the page's one primary action.
 * On the list's own page, also that a client was just deleted. */
function ClientListHeader({ total, section = false }: ClientListHeaderProps): ReactElement {
  const Heading = section ? "h2" : "h1";
  return (
    <>
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="flex flex-col gap-2">
          <Heading id="clients-title" className={section ? "text-xl font-semibold" : CONSOLE_TITLE}>
            {m.clients_title()}
          </Heading>
          {total === undefined ? undefined : (
            <p className="text-sm text-muted-foreground tabular-nums">
              {m.clients_total({ count: new Intl.NumberFormat(getLocale()).format(total) })}
            </p>
          )}
        </div>
        <Link
          to="/app/clients/new"
          className={linkButtonStyles(section ? "secondary" : "primary", "self-start sm:self-auto")}
        >
          {m.clients_new()}
        </Link>
      </div>
      {section ? undefined : <ErasedClientNote />}
    </>
  );
}

export { ClientListHeader };
