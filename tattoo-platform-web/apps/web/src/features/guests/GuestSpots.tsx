import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect, useId } from "react";

import { isRefusal, isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { Badge } from "@/ui/Badge.tsx";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { GuestSpot } from "./guestQueries.ts";
import { cancelSpot, groupSpots, guestFailureMessage, spotsKey, spotsQuery, spotStatusLabel } from "./guestQueries.ts";

interface RowProps {
  spot: GuestSpot;
  studioSlug: string;
  /** Current and upcoming spots can be cancelled; past ones are history. */
  cancellable: boolean;
  onSessionLost: (() => void) | undefined;
}

function CancelSpot({ spot, studioSlug, onSessionLost }: Omit<RowProps, "cancellable">): ReactElement {
  const queryClient = useQueryClient();
  const { mutate, isPending, error } = useMutation({
    mutationFn: () => cancelSpot(spot.id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: spotsKey(studioSlug) }),
    onError: (failure) => {
      if (isSessionLost(failure)) {
        onSessionLost?.();
      }
    },
  });
  const cancel = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <div className="flex flex-col items-start gap-2 sm:items-end">
      <Button aria-label={m.guest_cancel_named({ name: spot.guestName })} isPending={isPending} onPress={cancel}>
        {m.common_cancel()}
      </Button>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{guestFailureMessage(error, () => m.guest_cancel_failed())}</ErrorNote>
      )}
    </div>
  );
}

/** A row: the guest's name in `foreground`; email and days in `muted-foreground`; the status badge and "Cancelar" trailing. */
function SpotRow({ spot, studioSlug, cancellable, onSessionLost }: RowProps): ReactElement {
  return (
    <li className="flex min-h-14 flex-col gap-3 py-3 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
      <div className="flex min-w-0 flex-col gap-1">
        <span data-slot="guest-name" className="text-base break-words text-foreground">
          {spot.guestName}
        </span>
        <span className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
          <span className="tabular-nums">{formatSpotDates(spot)}</span>
          <span className="break-all">{spot.email}</span>
          {spot.announce ? <span>{m.guest_announced()}</span> : undefined}
        </span>
      </div>
      <div className="flex flex-wrap items-center gap-4">
        <Badge>{spotStatusLabel(spot)}</Badge>
        {cancellable ? <CancelSpot spot={spot} studioSlug={studioSlug} onSessionLost={onSessionLost} /> : undefined}
      </div>
    </li>
  );
}

interface GroupProps extends Omit<RowProps, "spot"> {
  title: string;
  spots: readonly GuestSpot[];
}

function SpotGroup({ title, spots, studioSlug, cancellable, onSessionLost }: GroupProps): ReactElement | undefined {
  const id = useId();
  if (spots.length === 0) {
    return undefined;
  }
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3">
      <h2 id={id} className="text-xl font-semibold">
        {title}
      </h2>
      <ul className="divide-y divide-border border-y border-border">
        {spots.map((spot) => (
          <SpotRow
            key={spot.id}
            spot={spot}
            studioSlug={studioSlug}
            cancellable={cancellable}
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

interface GuestSpotsProps {
  /** Part of the cache key, so switching studio never shows the previous studio's spots. */
  studioSlug: string;
  /** Called when the session or its active studio went away mid-visit, so the console can recheck. */
  onSessionLost?: (() => void) | undefined;
}

/** The studio's guest spots, grouped by the API's `access`: happening now, upcoming, and past. */
function GuestSpots({ studioSlug, onSessionLost }: GuestSpotsProps): ReactElement | undefined {
  const spots = useQuery(spotsQuery(studioSlug));
  const { refetch } = spots;
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  const lost = isSessionLost(spots.error);
  useEffect(() => {
    if (lost) {
      onSessionLost?.();
    }
  }, [lost, onSessionLost]);
  if (spots.isPending) {
    return <Skeleton />;
  }
  // A studio switched in another tab is said once, by the console's notice; /me is rechecked.
  if (spots.isError && isStudioSwitch(spots.error)) {
    return undefined;
  }
  if (spots.isError) {
    return (
      <div className="flex flex-col items-start gap-4">
        <ErrorNote>{guestFailureMessage(spots.error, () => m.guests_failed())}</ErrorNote>
        {isRefusal(spots.error) ? undefined : (
          <Button variant="ghost" onPress={retry}>
            {m.common_retry()}
          </Button>
        )}
      </div>
    );
  }
  if (spots.data.length === 0) {
    return <p className="max-w-(--container-prose) text-base text-muted-foreground">{m.guests_empty()}</p>;
  }
  const { active, upcoming, past } = groupSpots(spots.data);
  return (
    <div className="flex flex-col gap-12">
      {[
        { title: m.guests_group_active(), group: active, cancellable: true },
        { title: m.guests_group_upcoming(), group: upcoming, cancellable: true },
        { title: m.guests_group_past(), group: past, cancellable: false },
      ].map(({ title, group, cancellable }) => (
        <SpotGroup
          key={title}
          title={title}
          spots={group}
          cancellable={cancellable}
          studioSlug={studioSlug}
          onSessionLost={onSessionLost}
        />
      ))}
    </div>
  );
}

export type { GuestSpotsProps };
export { GuestSpots };
