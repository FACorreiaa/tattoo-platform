import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, RefObject } from "react";
import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";

import { isRefusal, isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { StatusBadge } from "@/ui/StatusBadge.tsx";

import type { GuestSpot } from "./guestQueries.ts";
import {
  cancelSpot,
  groupSpots,
  guestFailureMessage,
  spotsKey,
  spotsQuery,
  spotStatusBadge,
  spotStatusLabel,
} from "./guestQueries.ts";

interface RowProps {
  spot: GuestSpot;
  studioSlug: string;
  /** Current and upcoming spots can be cancelled; past ones are history. */
  cancellable: boolean;
  /** Called with the spot's id once it is cancelled, before the list reloads. */
  onCancelled: (spotId: string) => void;
  onSessionLost: (() => void) | undefined;
}

interface ConfirmCancelProps {
  isPending: boolean;
  error: Error | null;
  close: () => void;
  onConfirm: () => void;
}

function ConfirmCancel({ isPending, error, close, onConfirm }: ConfirmCancelProps): ReactElement {
  return (
    <>
      <p className="text-base text-muted-foreground">{m.guest_cancel_body()}</p>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{guestFailureMessage(error, () => m.guest_cancel_failed())}</ErrorNote>
      )}
      <div className="flex flex-wrap justify-end gap-3">
        <Button onPress={close}>{m.guest_cancel_keep()}</Button>
        <Button variant="primary" isPending={isPending} onPress={onConfirm}>
          {m.guest_cancel_confirm()}
        </Button>
      </div>
    </>
  );
}

/**
 * "Cancelar", then a dialog that asks first: it cannot be undone. A failure is said in the dialog. Once
 * cancelled, the row leaves for the past group and takes this button with it, so `GuestSpots` moves focus.
 */
function CancelSpot({ spot, studioSlug, onCancelled, onSessionLost }: Omit<RowProps, "cancellable">): ReactElement {
  const queryClient = useQueryClient();
  const [isOpen, setIsOpen] = useState(false);
  const { mutate, reset, isPending, error } = useMutation({
    mutationFn: () => cancelSpot(spot.id),
    // Still pending in both of these, so they close the dialog themselves, past the guard in `change`.
    onSuccess: async () => {
      onCancelled(spot.id);
      await queryClient.invalidateQueries({ queryKey: spotsKey(studioSlug) });
      setIsOpen(false);
    },
    onError: (failure) => {
      // The console says these two, on the page the dialog would cover.
      if (isSessionLost(failure) || isStudioSwitch(failure)) {
        setIsOpen(false);
      }
      if (isSessionLost(failure)) {
        onSessionLost?.();
      }
    },
  });
  const confirm = useCallback(() => {
    mutate();
  }, [mutate]);
  const change = useCallback(
    (next: boolean) => {
      // A request on its way cannot be taken back: the dialog stays until it is answered.
      if (isPending) {
        return;
      }
      // A dialog opened again starts clean.
      if (next) {
        reset();
      }
      setIsOpen(next);
    },
    [isPending, reset],
  );
  const dialog = useCallback(
    (close: () => void) => <ConfirmCancel isPending={isPending} error={error} close={close} onConfirm={confirm} />,
    [isPending, error, confirm],
  );
  const label = m.guest_cancel_named({ name: spot.guestName });
  const trigger = useMemo(() => <Button aria-label={label}>{m.common_cancel()}</Button>, [label]);
  return (
    <ModalDialog
      title={m.guest_cancel_title({ name: spot.guestName })}
      trigger={trigger}
      closeLabel={m.common_close()}
      isOpen={isOpen}
      onOpenChange={change}
    >
      {dialog}
    </ModalDialog>
  );
}

/** A row: the guest's name in `foreground`; email and days in `muted-foreground`; the status badge and "Cancelar" trailing. */
function SpotRow({ spot, studioSlug, cancellable, onCancelled, onSessionLost }: RowProps): ReactElement {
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
        <StatusBadge state={spotStatusBadge(spot)}>{spotStatusLabel(spot)}</StatusBadge>
        {cancellable ? (
          <CancelSpot spot={spot} studioSlug={studioSlug} onCancelled={onCancelled} onSessionLost={onSessionLost} />
        ) : undefined}
      </div>
    </li>
  );
}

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
