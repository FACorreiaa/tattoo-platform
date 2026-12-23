import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement, RefObject } from "react";
import { useCallback } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { BusyBlock } from "./agendaQueries.ts";
import { agendaFailureMessage, agendaKey, removeTimeOff, timeOffQuery } from "./agendaQueries.ts";
import { formatBlock } from "./timeOffForm.ts";

interface TimeOffRowProps {
  studioSlug: string;
  block: BusyBlock;
  timeZone: string;
  canEdit: boolean;
  /** Where focus goes when the row, and its button, are gone. */
  headingRef: RefObject<HTMLElement | null>;
}

/** One stretch of time off: when, its note, and "Remover" for who may. */
function TimeOffRow({ studioSlug, block, timeZone, canEdit, headingRef }: TimeOffRowProps): ReactElement {
  const queryClient = useQueryClient();
  const { id, note } = block;
  const when = formatBlock(block, timeZone);
  const { mutate, isPending, error } = useMutation({
    mutationFn: removeTimeOff,
    onSuccess: () => {
      headingRef.current?.focus();
      queryClient.setQueryData(
        timeOffQuery(studioSlug).queryKey,
        (listed) => listed && { ...listed, blocks: listed.blocks.filter((each) => each.id !== id) },
      );
      void queryClient.invalidateQueries({ queryKey: agendaKey(studioSlug) });
    },
  });
  useRecheckWhenLost(error);
  const remove = useCallback(() => {
    mutate(id);
  }, [id, mutate]);
  return (
    <li className="flex flex-col gap-2 border-b border-border py-3">
      <div className="flex min-h-11 items-center justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-base font-medium tabular-nums">{when}</span>
          {note === null ? undefined : <span className="text-sm wrap-anywhere text-muted-foreground">{note}</span>}
        </div>
        {canEdit ? (
          <Button aria-label={m.agenda_time_off_remove_named({ when })} isPending={isPending} onPress={remove}>
            {m.agenda_time_off_remove()}
          </Button>
        ) : undefined}
      </div>
      {error === null || isStudioSwitch(error) ? undefined : (
        <ErrorNote>{agendaFailureMessage(error, () => m.agenda_time_off_remove_failed())}</ErrorNote>
      )}
    </li>
  );
}

export { TimeOffRow };
