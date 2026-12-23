import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";

import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { PAGE_LINK } from "./pageLink.ts";

// The pages with this link are under the agenda's path: by itself the router would mark it current on them.
const EXACT = { exact: true };

/** Back to the present week. */
function AgendaBackLink(): ReactElement {
  return (
    <Link to="/app/agenda" activeOptions={EXACT} className={PAGE_LINK}>
      {m.session_back()}
    </Link>
  );
}

/** The way back to the agenda, over a page's title and what goes beside it. */
function PageTitle({ id, title, children }: { id: string; title: string; children?: ReactNode }): ReactElement {
  return (
    <div className="flex flex-col gap-2">
      <AgendaBackLink />
      <div className="flex flex-wrap items-center gap-3">
        <h1 id={id} className={`${CONSOLE_TITLE} min-w-0`}>
          {title}
        </h1>
        {children}
      </div>
    </div>
  );
}

export { AgendaBackLink, PageTitle };
