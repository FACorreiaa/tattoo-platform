import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { linkButtonStyles } from "@/ui/buttonStyles.ts";

interface ClientListHeaderProps {
  total: number | undefined;
  /**
   * The list is a section of another page (the home), which has its own title and primary action: the
   * title is a section title (`h2`, UI face at `text-xl`, weight 600) and "new client" a ghost button.
   */
  section?: boolean | undefined;
}

/** The client list's title, its total in the active locale, and "new client", the page's one primary action. */
function ClientListHeader({ total, section = false }: ClientListHeaderProps): ReactElement {
  const Heading = section ? "h2" : "h1";
  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div className="flex flex-col gap-2">
        <Heading
          id="clients-title"
          className={section ? "text-xl font-semibold" : "font-serif text-2xl font-medium tracking-display"}
        >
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
        className={linkButtonStyles(section ? "ghost" : "primary", "self-start sm:self-auto")}
      >
        {m.clients_new()}
      </Link>
    </div>
  );
}

export { ClientListHeader };
