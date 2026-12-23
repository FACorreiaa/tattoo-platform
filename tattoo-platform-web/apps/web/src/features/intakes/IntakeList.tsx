import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { IntakeRows, SkeletonRows } from "./IntakeRows.tsx";
import { IntakeStatusFilter } from "./IntakeStatusFilter.tsx";
import { LoadFailed } from "./LoadFailed.tsx";
import { useStatusFilter } from "./statusFilter.ts";
import { useIntakePages } from "./useIntakePages.ts";

/** The studio's requests, newest first, one status at a time: the filter is `?status=` in the address. */
function IntakeList({ studioSlug }: { studioSlug: string }): ReactElement {
  const status = useStatusFilter();
  const pages = useIntakePages(studioSlug, status);
  const { items, counts, error, retry, loadMore } = pages;
  const failed = error !== undefined && error !== null;
  return (
    <div className="flex flex-col gap-6">
      <IntakeStatusFilter status={status} counts={counts} />
      <LoadFailed error={error} failed={m.inbox_failed} onRetry={retry} />
      {items === undefined && !failed ? <SkeletonRows /> : undefined}
      {items === undefined ? undefined : (
        <IntakeRows studioSlug={studioSlug} items={items} counts={counts} focusId={pages.focusId} />
      )}
      <LoadFailed error={pages.moreError} failed={m.inbox_more_failed} />
      {pages.hasMore ? (
        <div>
          <Button isPending={pages.isLoadingMore} onPress={loadMore}>
            {m.inbox_more()}
          </Button>
        </div>
      ) : undefined}
    </div>
  );
}

export { IntakeList };
