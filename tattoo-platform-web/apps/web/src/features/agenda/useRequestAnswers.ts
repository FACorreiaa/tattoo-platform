import type { QueryClient } from "@tanstack/react-query";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { agendaFailureMessage } from "./agendaQueries.ts";
import { personOf } from "./agendaText.ts";
import { overtakenText } from "./requestText.ts";
import { isSessionGone, sessionQuery } from "./sessionQueries.ts";
import { useRefreshSessions } from "./useRefreshSessions.ts";
import type { Note, Said } from "./useSaid.ts";

interface Answers {
  /** What the answers given here came to, the last one first. */
  said: readonly Said[];
  /** The requests that no longer wait for an answer, whatever an older read says. */
  over: ReadonlySet<string>;
  /** `request` as it is now, and what to say of it. */
  answered: (request: Appointment, note: Note) => void;
  /** An answer that did not go through: the request says why when someone else, or the clock, got there first. */
  failed: (request: Appointment, error: Error) => void;
}

interface State {
  said: readonly Said[];
  over: ReadonlySet<string>;
}

/** Adds what was said last. The ones before it go, but for those with a message that is still to be sent. */
function withSaid({ said, over }: State, next: Omit<Said, "turn">, overId?: string): State {
  const turn = (said[0]?.turn ?? 0) + 1;
  return {
    said: [{ ...next, turn }, ...said.filter(({ news }) => news !== undefined)],
    over: overId === undefined ? over : new Set([...over, overId]),
  };
}

/** How the request stands now; undefined when it cannot be read. */
async function readStatus(
  queryClient: QueryClient,
  studioSlug: string,
  requestId: string,
): Promise<Appointment["status"] | undefined> {
  try {
    const { status } = await queryClient.query({ ...sessionQuery(studioSlug, requestId), staleTime: 0 });
    return status;
  } catch {
    return undefined;
  }
}

/** What came of the answers given in the list, whose rows are gone by the time there is something to say. */
function useRequestAnswers(studioSlug: string): Answers {
  const queryClient = useQueryClient();
  const refresh = useRefreshSessions(studioSlug, undefined);
  const [state, setState] = useState<State>({ said: [], over: new Set() });
  const answered = useCallback(
    ({ id }: Appointment, note: Note) => {
      setState((current) => withSaid(current, note, id));
      refresh();
    },
    [refresh],
  );
  const failed = useCallback(
    (request: Appointment, error: Error) => {
      const say = (text: string, overId?: string): void => {
        setState((current) => withSaid(current, { text: `${personOf(request)}: ${text}`, isError: true }, overId));
      };
      if (isStudioSwitch(error)) {
        return;
      }
      if (codeOf(error) === "invalid_transition") {
        void (async () => {
          say(overtakenText(await readStatus(queryClient, studioSlug, request.id)), request.id);
          refresh();
        })();
        return;
      }
      const isGone = isSessionGone(error);
      say(agendaFailureMessage(error, m.request_answer_failed), isGone ? request.id : undefined);
      if (isGone) {
        refresh();
      }
    },
    [queryClient, refresh, studioSlug],
  );
  return { ...state, answered, failed };
}

export type { Answers };
export { useRequestAnswers };
