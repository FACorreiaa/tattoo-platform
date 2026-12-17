import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { ME_QUERY_KEY } from "@/features/session/useMe.ts";
import { codeOf, isSessionLost, isStudioSwitch } from "@/lib/apiFailure.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";
import { CONSOLE_TITLE } from "@/ui/typography.ts";

import type { GuestSpotSummary } from "./guestQueries.ts";
import { acceptSpot, formatOpensAt, guestFailureMessage } from "./guestQueries.ts";

const LINE = "text-base text-muted-foreground";

/** "Aceitar": confirms the spot, then reloads `/me`, which opens the console once the window is open. */
function Invitation({ spotId }: { spotId: string }): ReactElement {
  const queryClient = useQueryClient();
  const { mutate, isPending, error } = useMutation({
    mutationFn: () => acceptSpot(spotId),
    // Stays pending until `/me` is back, so the button spins until the page changes.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY }),
    onError: (failure) => {
      // Gone from the session, or no longer an invitation: `/me` says what the spot is now.
      if (isSessionLost(failure) || codeOf(failure) === "spot_not_invited") {
        void queryClient.invalidateQueries({ queryKey: ME_QUERY_KEY });
      }
    },
  });
  const accept = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <div className="flex flex-col items-start gap-4">
      <p className={LINE}>{m.spot_invited()}</p>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{guestFailureMessage(error, () => m.spot_accept_failed())}</ErrorNote>
      )}
      <Button variant="primary" isPending={isPending} onPress={accept}>
        {m.spot_accept()}
      </Button>
    </div>
  );
}

/** The one line that says where the spot stands, read from the API's `status` and `access`. */
function StatusLine({ spot }: { spot: GuestSpotSummary | undefined }): ReactElement {
  if (spot === undefined) {
    return <p className={LINE}>{m.guest_spot_inactive()}</p>;
  }
  if (spot.access === "cancelled") {
    return <p className={LINE}>{m.spot_cancelled()}</p>;
  }
  if (spot.access === "ended") {
    return <p className={LINE}>{m.spot_ended()}</p>;
  }
  if (spot.status === "invited") {
    return <Invitation spotId={spot.id} />;
  }
  return <p className={LINE}>{m.spot_opens({ date: formatOpensAt(spot.accessOpensAt, spot.timeZone) })}</p>;
}

interface SpotStatusProps {
  studioName: string;
  /** The guest's spot at this studio, as `/me` gives it; absent when they have none. */
  spot: GuestSpotSummary | undefined;
}

/**
 * What a guest outside their access window sees in place of the console's pages: the studio, the
 * spot's days and where it stands. An invitation can be accepted here; nothing else is asked of the API.
 */
function SpotStatus({ studioName, spot }: SpotStatusProps): ReactElement {
  return (
    <section aria-labelledby="spot-status-title" className="flex max-w-(--container-prose) flex-col gap-6">
      <div className="flex flex-col gap-2">
        <h1 id="spot-status-title" className={CONSOLE_TITLE}>
          {studioName}
        </h1>
        {spot === undefined ? undefined : <p className="text-lg text-foreground">{formatSpotDates(spot)}</p>}
      </div>
      <StatusLine spot={spot} />
    </section>
  );
}

export type { SpotStatusProps };
export { SpotStatus };
