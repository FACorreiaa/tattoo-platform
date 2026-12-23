import type { ReactElement } from "react";
import { useCallback } from "react";

import { LeadSession } from "@/features/agenda/LeadSession.tsx";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { DeleteIntakeDialog } from "./DeleteIntakeDialog.tsx";
import { BookLink, ClientLink } from "./IntakeLinks.tsx";
import type { Intake, IntakeStatus } from "./intakeQueries.ts";
import { useIntakeWrites } from "./useIntakeWrites.ts";
import type { Outcome } from "./writeOutcome.ts";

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

/** Until it has a session, or again once that one is cancelled. */
function canBook({ appointment, status }: Intake): boolean {
  return status === "new" || status === "replied" || (status === "booked" && appointment?.status === "cancelled");
}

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

function takeFocus(words: HTMLElement | null): void {
  words?.focus();
}

/** What the last press came to. The words take focus when the button that was pressed is no longer there. */
function OutcomeNote({ outcome }: { outcome: Outcome }): ReactElement {
  const words = outcome.isError ? <ErrorNote>{outcome.text}</ErrorNote> : outcome.text;
  return outcome.takesFocus ? (
    <div ref={takeFocus} tabIndex={-1} className="text-sm text-muted-foreground">
      {words}
    </div>
  ) : (
    <div>{words}</div>
  );
}

/**
 * What the studio does with a request: its session, booked or opened, the statuses it can go to, and its client,
 * made or opened. Only a request
 * without a client can be erased: with one, it is part of the client's record.
 */
function IntakeActions({ studioSlug, intake }: { studioSlug: string; intake: Intake }): ReactElement {
  const { move, moving, convert, isConverting, erase, isErasing, outcome } = useIntakeWrites(studioSlug, intake.id);
  const { appointment, client, status } = intake;
  return (
    <div className="flex flex-col gap-3">
      {appointment === undefined ? undefined : <LeadSession studioSlug={studioSlug} appointment={appointment} />}
      <div className="flex flex-wrap gap-3">
        {canBook(intake) ? <BookLink intakeId={intake.id} /> : undefined}
        {MOVES[status].map((to) => (
          <MoveButton key={to} to={to} isPending={moving === to} onMove={move} />
        ))}
        {client === undefined ? (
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
        ) : (
          <ClientLink clientId={client.id} />
        )}
      </div>
      {outcome === undefined ? undefined : <OutcomeNote outcome={outcome} />}
    </div>
  );
}

export { IntakeActions };
