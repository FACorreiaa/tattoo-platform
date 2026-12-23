import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";

import { m } from "@/paraglide/messages.js";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import { PAGE_LINK } from "./pageLink.ts";

/** Back to the present week. */
function AgendaBackLink(): ReactElement {
  return (
    <Link to="/app/agenda" className={PAGE_LINK}>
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
