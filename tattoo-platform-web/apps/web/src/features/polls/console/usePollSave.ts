import type { UseMutateFunction } from "@tanstack/react-query";
import { useMutation, useQueryClient } from "@tanstack/react-query";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Poll, PollInput } from "./pollQueries.ts";
import { createPoll, pollFailureMessage, pollsKey, updatePoll } from "./pollQueries.ts";

interface Refused {
  question?: string;
  options?: string;
  closesOn?: string;
  general?: string;
}

/** What the API refused, said where it belongs: the question's, the list's, or a note under the form. */
function serverErrors(error: Error | null): Refused {
  if (error === null || isStudioSwitch(error)) {
    return {};
  }
  const said = pollFailureMessage(error, () => m.poll_save_failed());
  const code = codeOf(error);
  if (code === "invalid_poll_question") {
    return { question: said };
  }
  if (code === "invalid_poll_closes_on") {
    return { closesOn: said };
  }
  return code === "invalid_poll_options" ? { options: said } : { general: said };
}

interface PollSave {
  mutate: UseMutateFunction<Poll, Error, PollInput>;
  reset: () => void;
  isPending: boolean;
  refused: Refused;
}

/**
 * Creates a poll, or replaces the draft with this id, and reads the polls again before `onSaved`. Saves of one poll
 * go one at a time, so the last one pressed is the one that stays.
 */
function usePollSave(
  studioSlug: string,
  pollId: string | undefined,
  onSaved: ((poll: Poll) => void) | undefined,
): PollSave {
  const queryClient = useQueryClient();
  const { mutate, reset, isPending, error } = useMutation({
    mutationFn: (input: PollInput) => (pollId === undefined ? createPoll(input) : updatePoll(pollId, input)),
    scope: { id: `poll-save-${pollId ?? "new"}` },
    onSuccess: async (saved) => {
      await queryClient.invalidateQueries({ queryKey: pollsKey(studioSlug) });
      onSaved?.(saved);
    },
  });
  return { mutate, reset, isPending, refused: serverErrors(error) };
}

export { usePollSave };
