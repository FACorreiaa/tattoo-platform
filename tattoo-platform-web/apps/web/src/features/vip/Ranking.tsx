import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { Key, Selection } from "react-aria-components";
import { ToggleButton, ToggleButtonGroup } from "react-aria-components";

import { isRefusal, isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { RankingRow } from "./RankingRow.tsx";
import type { RankingView, VipRankingEntry } from "./vipQueries.ts";
import { rankingQuery, vipFailureMessage } from "./vipQueries.ts";

const VIEWS: readonly RankingView[] = ["active", "tattooed"];
const VIEW_LABELS: Readonly<Record<RankingView, () => string>> = {
  active: () => m.vip_view_active(),
  tattooed: () => m.vip_view_tattooed(),
};
const SKELETON_WIDTHS = ["w-40", "w-56", "w-48", "w-36", "w-52"] as const;

// The nav's active look for the chosen view: `accent-text` at weight 600 on `surface-raised`.
const TOGGLE =
  "inline-flex min-h-11 items-center justify-center rounded-md border border-line-strong px-4 text-base font-medium text-fg-muted transition-colors duration-fast ease-out data-hovered:text-fg data-selected:bg-surface-raised data-selected:font-semibold data-selected:text-accent-text";

function isView(key: Key | undefined): key is RankingView {
  return VIEWS.some((view) => view === key);
}

function ViewToggle({ view, onView }: { view: RankingView; onView: (view: RankingView) => void }): ReactElement {
  const selected = useMemo(() => new Set<Key>([view]), [view]);
  const change = useCallback(
    (keys: Selection) => {
      const [key] = keys === "all" ? [] : [...keys];
      if (isView(key)) {
        onView(key);
      }
    },
    [onView],
  );
  return (
    <ToggleButtonGroup
      aria-label={m.vip_view_label()}
      selectionMode="single"
      disallowEmptySelection
      selectedKeys={selected}
      onSelectionChange={change}
      className="flex flex-wrap gap-2"
    >
      {VIEWS.map((option) => (
        <ToggleButton key={option} id={option} className={TOGGLE}>
          {VIEW_LABELS[option]()}
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  );
}

function SkeletonRows(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-line">
        {SKELETON_WIDTHS.map((width) => (
          <li key={width} className="flex min-h-14 flex-col justify-center gap-2 py-3 pl-10">
            <span className={`h-4 rounded-sm bg-surface-raised motion-safe:animate-pulse ${width}`} />
            <span className="h-3 w-32 rounded-sm bg-surface-raised motion-safe:animate-pulse" />
          </li>
        ))}
      </ul>
    </div>
  );
}

function Rows({ entries, view }: { entries: VipRankingEntry[]; view: RankingView }): ReactElement {
  if (entries.length === 0) {
    return (
      <p className="max-w-(--container-prose) text-base text-fg-muted">
        {view === "active" ? m.vip_ranking_empty_active() : m.vip_ranking_empty_tattooed()}
      </p>
    );
  }
  return (
    <ol className="divide-y divide-line border-y border-line">
      {entries.map((entry) => (
        <RankingRow key={entry.client.id} entry={entry} />
      ))}
    </ol>
  );
}

interface RankingProps {
  studioSlug: string;
  /** Called when the session or its active studio went away mid-visit, so the console can recheck. */
  onSessionLost?: (() => void) | undefined;
}

/**
 * The studio's top 20 by VIP score, "Mais ativos" (every client) or "Já tatuados" (a session in the
 * last 24 months). Switching keeps the last list on screen until the other arrives.
 */
function Ranking({ studioSlug, onSessionLost }: RankingProps): ReactElement {
  const [view, setView] = useState<RankingView>("active");
  const ranking = useQuery({ ...rankingQuery(studioSlug, view), placeholderData: keepPreviousData });
  const { refetch } = ranking;
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  const lost = isSessionLost(ranking.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  return (
    <div className="flex flex-col gap-6">
      <ViewToggle view={view} onView={setView} />
      {ranking.isPending ? <SkeletonRows /> : undefined}
      {/* A studio switched in another tab is said once, by the console's notice. */}
      {ranking.isError && !isStudioSwitch(ranking.error) ? (
        <div className="flex flex-col items-start gap-4">
          <ErrorNote>{vipFailureMessage(ranking.error, () => m.vip_ranking_failed())}</ErrorNote>
          {isRefusal(ranking.error) ? undefined : (
            <Button variant="ghost" onPress={retry}>
              {m.common_retry()}
            </Button>
          )}
        </div>
      ) : undefined}
      {ranking.isSuccess ? <Rows entries={ranking.data.items} view={view} /> : undefined}
    </div>
  );
}

export type { RankingProps };
export { Ranking };
