import type { ReactElement } from "react";

import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { StatusBadge } from "@/ui/StatusBadge.tsx";

import type { CancelSpotProps } from "./CancelSpot.tsx";
import { CancelSpot } from "./CancelSpot.tsx";
import { spotStatusBadge, spotStatusLabel } from "./guestQueries.ts";
import { HoursLink } from "./HoursLink.tsx";

interface RowProps extends CancelSpotProps {
  /** Current and upcoming spots can be cancelled; past ones are history. */
  cancellable: boolean;
}

/** A row: the guest's name in `foreground`; email and days in `muted-foreground`; the hours, status badge and "Cancelar" trailing. */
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
        {cancellable ? <HoursLink spot={spot} /> : undefined}
        <StatusBadge state={spotStatusBadge(spot)}>{spotStatusLabel(spot)}</StatusBadge>
        {cancellable ? (
          <CancelSpot spot={spot} studioSlug={studioSlug} onCancelled={onCancelled} onSessionLost={onSessionLost} />
        ) : undefined}
      </div>
    </li>
  );
}

export type { RowProps };
export { SpotRow };
