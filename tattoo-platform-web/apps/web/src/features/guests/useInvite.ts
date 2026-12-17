import type { CalendarDate } from "@internationalized/date";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { SubmitEvent } from "react";
import { useCallback, useMemo, useState } from "react";

import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { InviteInput, InviteResult } from "./guestQueries.ts";
import { guestFailureMessage, inviteGuest, spotsKey } from "./guestQueries.ts";

type Field = "email" | "guestName" | "startsOn" | "endsOn" | "form";
type Problem = { field: Field; message: string } | undefined;

interface Draft {
  email: string;
  guestName: string;
  startsOn: CalendarDate | null;
  endsOn: CalendarDate | null;
  announce: boolean;
}

// oxlint-disable-next-line unicorn/no-null -- React Aria's value for an empty date field
const EMPTY: Draft = { email: "", guestName: "", startsOn: null, endsOn: null, announce: false };

/** Where each refusal the invitation can get is said: next to its field, or above the button. */
const FIELD_OF: Readonly<Record<string, Field>> = {
  invalid_email: "email",
  already_member: "email",
  invalid_guest_name: "guestName",
  invalid_dates: "endsOn",
};

function placeFailure(error: unknown): Problem {
  if (isStudioSwitch(error)) {
    // The console's notice says so; the form adds nothing.
    return undefined;
  }
  const code = codeOf(error);
  return {
    field: (code === undefined ? undefined : FIELD_OF[code]) ?? "form",
    message: guestFailureMessage(error, () => m.invite_failed()),
  };
}

/** The message for `field`, if the problem is there. */
function errorAt(problem: Problem, field: Field): string | undefined {
  return problem?.field === field ? problem.message : undefined;
}

/** The request, once both days are chosen; else the field that still needs one. */
function toInput(draft: Draft): InviteInput | Field {
  if (draft.startsOn === null) {
    return "startsOn";
  }
  if (draft.endsOn === null) {
    return "endsOn";
  }
  const { email, guestName, announce } = draft;
  return { email, guestName, announce, startsOn: draft.startsOn.toString(), endsOn: draft.endsOn.toString() };
}

interface Invite {
  draft: Draft;
  /** Each field's change handler, made once. */
  change: { [Name in keyof Draft]: (value: Draft[Name]) => void };
  submit: (event: SubmitEvent<HTMLFormElement>) => void;
  problem: Problem;
  outcome: InviteResult | undefined;
  isPending: boolean;
}

function useDraft(): { draft: Draft; setDraft: (next: Draft) => void; change: Invite["change"] } {
  const [draft, setDraft] = useState(EMPTY);
  // `setDraft` never changes, so neither do the handlers.
  const change = useMemo<Invite["change"]>(() => {
    function setter<Name extends keyof Draft>(name: Name): (value: Draft[Name]) => void {
      return (value) => {
        setDraft((current) => ({ ...current, [name]: value }));
      };
    }
    return {
      email: setter("email"),
      guestName: setter("guestName"),
      startsOn: setter("startsOn"),
      endsOn: setter("endsOn"),
      announce: setter("announce"),
    };
  }, []);
  return { draft, setDraft, change };
}

/**
 * The invitation form's state: the draft, where a refusal is said, and the answer. A success clears
 * the draft and reloads the studio's spots.
 */
function useInvite(studioSlug: string): Invite {
  const queryClient = useQueryClient();
  const { draft, setDraft, change } = useDraft();
  const [problem, setProblem] = useState<Problem>(undefined);
  const { mutate, isPending, data } = useMutation({
    mutationFn: inviteGuest,
    onMutate: () => {
      setProblem(undefined);
    },
    onSuccess: async () => {
      setDraft(EMPTY);
      await queryClient.invalidateQueries({ queryKey: spotsKey(studioSlug) });
    },
    onError: (error) => {
      setProblem(placeFailure(error));
    },
  });
  const submit = useCallback(
    (event: SubmitEvent<HTMLFormElement>) => {
      event.preventDefault();
      const input = toInput(draft);
      if (typeof input === "string") {
        setProblem({ field: input, message: m.invite_dates_required() });
        return;
      }
      mutate(input);
    },
    [draft, mutate],
  );
  return { draft, change, submit, problem, outcome: data, isPending };
}

export type { Draft, Field, Invite, Problem };
export { errorAt, useInvite };
