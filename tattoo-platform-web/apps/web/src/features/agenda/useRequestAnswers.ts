import { useCallback, useState } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { agendaFailureMessage } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { useRefreshSessions } from "./useRefreshSessions.ts";
import type { Fate, Said } from "./useSaid.ts";

interface State {
  /** What the answers given here came to, the last one first. */
  said: readonly Said[];
  /** The requests that no longer wait for an answer, whatever an older read says. */
  over: ReadonlySet<string>;
}

interface Answers extends State {
  /** `request` waits no more, by an answer given here or not: what to say of it. */
  answered: (request: Appointment, fate: Fate) => void;
  /** An answer that did not go through, to a request that still waits. */
  failed: (request: Appointment, error: Error) => void;
}

/** Adds what was said last. The ones before it go, but for those with a message that is still to be sent, or was not. */
function withSaid({ said, over }: State, next: Fate, overId?: string): State {
  const turn = (said[0]?.turn ?? 0) + 1;
  return {
    said: [{ ...next, turn }, ...said.filter(({ news, unsent }) => news !== undefined || unsent !== undefined)],
    over: overId === undefined ? over : new Set([...over, overId]),
  };
}

/** What went wrong with a request, by the name of whoever asked: in a list the words alone do not say which. */
function named(request: Appointment, text: string): string {
  return `${personOf(request)}: ${text}`;
}

/** What came of the answers given in the list, whose rows are gone by the time there is something to say. */
function useRequestAnswers(studioSlug: string): Answers {
  const refresh = useRefreshSessions(studioSlug, undefined);
  const [state, setState] = useState<State>({ said: [], over: new Set() });
  const answered = useCallback(
    (request: Appointment, fate: Fate) => {
      const next = fate.isError === true ? { ...fate, text: named(request, fate.text) } : fate;
      setState((current) => withSaid(current, next, request.id));
      refresh();
    },
    [refresh],
  );
  const failed = useCallback((request: Appointment, error: Error) => {
    if (!isStudioSwitch(error)) {
      const text = named(request, agendaFailureMessage(error, m.request_answer_failed));
      setState((current) => withSaid(current, { text, isError: true }));
    }
  }, []);
  return { ...state, answered, failed };
}

export type { Answers };
export { useRequestAnswers };
