import type { ReactElement, ReactNode } from "react";

import { CONSOLE_TITLE } from "@/ui/typography.ts";

interface PageHeaderProps {
  id: string;
  title: string;
  lead: string;
  /** The link to the page this one goes with. */
  children?: ReactNode;
}

/** The title of an agenda page, what it is for, and the way to its companion page. The title can take focus. */
function PageHeader({ id, title, lead, children }: PageHeaderProps): ReactElement {
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-2">
      <h1 id={id} tabIndex={-1} className={CONSOLE_TITLE}>
        {title}
      </h1>
      <p className="text-base text-muted-foreground">{lead}</p>
      {children}
    </div>
  );
}

export { PageHeader };
