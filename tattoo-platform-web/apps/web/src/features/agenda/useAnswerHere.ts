import { useCallback } from "react";

import type { AgendaDays } from "./agendaDays.ts";
import type { Appointment } from "./agendaQueries.ts";
import { useConfirmRequest } from "./useConfirmRequest.ts";
import type { FateOf } from "./useRequestFate.ts";
import { useRequestFate } from "./useRequestFate.ts";
import type { Fate, Note } from "./useSaid.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

interface AnswerHere {
  confirm: () => void;
  isConfirming: boolean;
  fateOf: FateOf;
  /** The request as it was answered. */
  answered: (after: Appointment, note: Note) => void;
  /** It was answered, or ended, some other way. */
  over: (fate: Fate) => void;
}

/** The page itself has the message to send by hand, for as long as the session stands as it does. */
function withoutNews(fate: Fate): Fate {
  return { ...fate, news: undefined };
}

/** Answers a request on its own page, which then shows what it became. */
function useAnswerHere(requestId: string, agenda: AgendaDays, desk: SessionDesk): AnswerHere {
  const { studioSlug, store, finish, refresh, fail } = desk;
  const fateOf = useRequestFate(studioSlug, agenda);
  const answered = useCallback(
    (after: Appointment, note: Note) => {
      store(after);
      finish(withoutNews(note));
    },
    [finish, store],
  );
  const over = useCallback(
    (fate: Fate) => {
      refresh();
      finish(withoutNews(fate));
    },
    [finish, refresh],
  );
  const { confirm, isPending } = useConfirmRequest(requestId, {
    zone: agenda,
    fateOf,
    onConfirmed: answered,
    onOver: over,
    onFailed: fail,
  });
  return { confirm, isConfirming: isPending, fateOf, answered, over };
}

export { useAnswerHere };
