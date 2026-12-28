import { useQuery } from "@tanstack/react-query";
import type { ReactElement, RefObject } from "react";
import { useCallback, useEffect, useId, useRef, useState } from "react";

import { isRefusal, isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { GuestSpot } from "./guestQueries.ts";
import { groupSpots, guestFailureMessage, spotsQuery } from "./guestQueries.ts";
import type { RowProps } from "./SpotRow.tsx";
import { SpotRow } from "./SpotRow.tsx";

interface GroupProps extends Omit<RowProps, "spot"> {
  title: string;
  spots: readonly GuestSpot[];
  /** Given for a group whose heading takes focus. */
  headingRef: RefObject<HTMLHeadingElement | null> | undefined;
}

function SpotGroup({
  title,
  spots,
  headingRef,
  studioSlug,
  cancellable,
  onCancelled,
  onSessionLost,
}: GroupProps): ReactElement | undefined {
  const id = useId();
  if (spots.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <h2
        id={id}
        ref={headingRef}
        tabIndex={headingRef === undefined ? undefined : -1}
        className="text-lg font-semibold"
      >
        {title}
      </h2>
      <ul className="divide-y divide-border border-y border-border">
        {spots.map((spot) => (
          <SpotRow
            key={spot.id}
            spot={spot}
            studioSlug={studioSlug}
            cancellable={cancellable}
            onCancelled={onCancelled}
            onSessionLost={onSessionLost}
          />
        ))}
      </ul>
    </section>
  );
}

function Skeleton(): ReactElement {
  return (
    <div aria-busy="true">
      <output className="sr-only">{m.common_loading()}</output>
      <ul aria-hidden="true" className="divide-y divide-border">
        {["w-40", "w-56", "w-48"].map((width) => (
          <li key={width} className="flex min-h-14 flex-col justify-center gap-2 py-3">
            <span className={`h-4 rounded-sm bg-muted motion-safe:animate-pulse ${width}`} />
            <span className="h-3 w-32 rounded-sm bg-muted motion-safe:animate-pulse" />
          </li>
        ))}
      </ul>
    </div>
  );
}

function SpotsFailure({ error, refetch }: { error: unknown; refetch: () => Promise<unknown> }): ReactElement {
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  return (
    <div className="flex flex-col items-start gap-4">
      <ErrorNote>{guestFailureMessage(error, () => m.guests_failed())}</ErrorNote>
      {isRefusal(error) ? undefined : (
        <Button variant="ghost" onPress={retry}>
          {m.common_retry()}
        </Button>
      )}
    </div>
  );
}

interface FocusAfterCancel {
  pastHeading: RefObject<HTMLHeadingElement | null>;
  onCancelled: (spotId: string) => void;
}

/**
 * Cancelling a spot takes its row, and the button that had focus, out of its group. Focus goes to the past
 * group's heading, but only once the reloaded list shows the spot there: before, there may be no such group.
 */
function useFocusAfterCancel(spots: readonly GuestSpot[] | undefined): FocusAfterCancel {
  const pastHeading = useRef<HTMLHeadingElement>(null);
  const [cancelledId, setCancelledId] = useState<string>();
  const hasMoved = spots?.some(({ id, access }) => id === cancelledId && access === "cancelled") ?? false;
  useEffect(() => {
    if (hasMoved) {
      pastHeading.current?.focus();
    }
  }, [hasMoved]);
  return { pastHeading, onCancelled: setCancelledId };
}

interface GuestSpotsProps {
  /** Part of the cache key, so switching studio never shows the previous studio's spots. */
  studioSlug: string;
  /** Called when the session or its active studio went away mid-visit, so the console can recheck. */
  onSessionLost?: (() => void) | undefined;
}

/** The studio's guest spots, grouped by the API's `access`: happening now, upcoming, and past. */
function GuestSpots({ studioSlug, onSessionLost }: GuestSpotsProps): ReactElement | undefined {
  const spots = useQuery(spotsQuery(studioSlug));
  const lost = isSessionLost(spots.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  const { pastHeading, onCancelled } = useFocusAfterCancel(spots.data);
  if (spots.isPending) {
    return <Skeleton />;
  }
  // A studio switched in another tab is said once, by the console's notice; /me is rechecked.
  if (spots.isError && isStudioSwitch(spots.error)) {
    return undefined;
  }
  if (spots.isError) {
    return <SpotsFailure error={spots.error} refetch={spots.refetch} />;
  }
  if (spots.data.length === 0) {
    return <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.guests_empty()}</p>;
  }
  const { active, upcoming, past } = groupSpots(spots.data);
  return (
    <div className="flex flex-col gap-12">
      {[
        { title: m.guests_group_active(), group: active, cancellable: true, headingRef: undefined },
        { title: m.guests_group_upcoming(), group: upcoming, cancellable: true, headingRef: undefined },
        { title: m.guests_group_past(), group: past, cancellable: false, headingRef: pastHeading },
      ].map(({ title, group, cancellable, headingRef }) => (
        <SpotGroup
          key={title}
          title={title}
          spots={group}
          headingRef={headingRef}
          cancellable={cancellable}
          studioSlug={studioSlug}
          onCancelled={onCancelled}
          onSessionLost={onSessionLost}
        />
      ))}
    </div>
  );
}

export type { GuestSpotsProps };
export { GuestSpots };
