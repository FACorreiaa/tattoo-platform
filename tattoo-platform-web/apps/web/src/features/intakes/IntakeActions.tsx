import type { ReactElement } from "react";
import { useCallback } from "react";

import { LeadSession } from "@/features/agenda/LeadSession.tsx";
import { useIsGuest } from "@/features/session/activeSession.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import { DeleteIntakeDialog } from "./DeleteIntakeDialog.tsx";
import { BookLink, ClientLink } from "./IntakeLinks.tsx";
import type { Intake, IntakeStatus } from "./intakeQueries.ts";
import { OutcomeNote } from "./OutcomeNote.tsx";
import { useIntakeWrites } from "./useIntakeWrites.ts";

/** Where the API lets a request go from each status. */
const MOVES: Readonly<Record<IntakeStatus, readonly IntakeStatus[]>> = {
  new: ["replied", "booked", "archived"],
  replied: ["booked", "archived"],
  booked: ["archived"],
  archived: ["new"],
};

const MOVE_LABELS: Readonly<Record<IntakeStatus, () => string>> = {
  new: () => m.inbox_restore(),
  replied: () => m.inbox_mark_replied(),
  booked: () => m.inbox_mark_booked(),
  archived: () => m.inbox_archive(),
};

interface MoveButtonProps {
  to: IntakeStatus;
  isPending: boolean;
  onMove: (status: IntakeStatus) => void;
}

function MoveButton({ to, isPending, onMove }: MoveButtonProps): ReactElement {
  const press = useCallback(() => {
    onMove(to);
  }, [onMove, to]);
  return (
    <Button isPending={isPending} onPress={press}>
      {MOVE_LABELS[to]()}
    </Button>
  );
}

/**
 * What the studio does with a request: its session, booked or opened, the statuses it can go to, and its client,
 * made or opened. Only a request without a client can be erased: with one, it is part of the client's record. A guest
 * answers and files theirs; sessions, clients and erasing are the staff's.
 */
function IntakeActions({ studioSlug, intake }: { studioSlug: string; intake: Intake }): ReactElement {
  const { move, moving, convert, isConverting, erase, isErasing, outcome } = useIntakeWrites(studioSlug, intake.id);
  const isGuest = useIsGuest();
  const { appointment, client, status } = intake;
  return (
    <div className="flex flex-col gap-3">
      {appointment === undefined ? undefined : <LeadSession studioSlug={studioSlug} appointment={appointment} />}
      <div className="flex flex-wrap gap-3">
        {isGuest ? undefined : <BookLink intake={intake} />}
        {MOVES[status].map((to) => (
          <MoveButton key={to} to={to} isPending={moving === to} onMove={move} />
        ))}
        {client === undefined && !isGuest ? (
          <>
            <Button isPending={isConverting} onPress={convert}>
              {m.client_create()}
            </Button>
            <DeleteIntakeDialog
              name={intake.name}
              isPending={isErasing}
              isDisabled={moving !== undefined || isConverting}
              onConfirm={erase}
            />
          </>
        ) : undefined}
        {client === undefined ? undefined : <ClientLink clientId={client.id} />}
      </div>
      {outcome === undefined ? undefined : <OutcomeNote outcome={outcome} />}
    </div>
  );
}

export { IntakeActions };
