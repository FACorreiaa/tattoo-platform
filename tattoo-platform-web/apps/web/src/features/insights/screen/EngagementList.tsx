import { useQuery } from "@tanstack/react-query";
import type { ReactElement, ReactNode } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { MoreRows } from "./MoreRows.tsx";
import type { EngagementItem, EngagementOrder } from "./overviewQueries.ts";
import { engagementQuery } from "./overviewQueries.ts";
import { useFirstRows } from "./useFirstRows.ts";

const SECTION_TITLE = "text-xl font-semibold";
const NO_ITEMS: readonly EngagementItem[] = [];

interface EngagementListProps {
  studioSlug: string;
  order: EngagementOrder;
  /** The section's id, for its heading. */
  id: string;
  title: string;
  lead?: string | undefined;
  /** What to say when the list is empty. */
  empty: string;
  /** The table of a list that has clients. */
  children: (items: readonly EngagementItem[]) => ReactNode;
}

/**
 * One ranking of the studio's clients (`listEngagement`), with its own loading, failure and empty states: its
 * first rows, and the rest behind "Ver mais".
 */
function EngagementList({ studioSlug, order, id, title, lead, empty, children }: EngagementListProps): ReactElement {
  const list = useQuery(engagementQuery(studioSlug, order));
  useRecheckWhenLost(list.error);
  const { shown, hasMore, isOpen, toggle } = useFirstRows(list.data ?? NO_ITEMS);
  return (
    <section aria-labelledby={id} className="flex flex-col gap-4">
      <div className="flex max-w-(--container-prose) flex-col gap-2">
        <h2 id={id} className={SECTION_TITLE}>
          {title}
        </h2>
        {lead === undefined ? undefined : <p className="text-base text-muted-foreground">{lead}</p>}
      </div>
      {list.isPending ? <output className="text-base text-muted-foreground">{m.common_loading()}</output> : undefined}
      {/* A studio switched in another tab is said once, by the console's notice. */}
      {list.isError && !isStudioSwitch(list.error) ? <ErrorNote>{m.insights_list_failed()}</ErrorNote> : undefined}
      {list.isSuccess && list.data.length === 0 ? (
        <p className="text-base text-muted-foreground">{empty}</p>
      ) : undefined}
      {shown.length > 0 ? children(shown) : undefined}
      {hasMore ? <MoreRows isOpen={isOpen} onToggle={toggle} headingId={id} /> : undefined}
    </section>
  );
}

export type { EngagementListProps };
export { EngagementList };
