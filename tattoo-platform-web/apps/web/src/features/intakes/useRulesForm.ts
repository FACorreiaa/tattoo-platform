import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { Dispatch, SetStateAction } from "react";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import type { StyleGroupList } from "@/features/styles/groupsQueries.ts";
import { styleGroupsKey } from "@/features/styles/groupsQueries.ts";
import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { useSingleFlight } from "@/lib/useSingleFlight.ts";
import { m } from "@/paraglide/messages.js";

import type { RulesDraft, RulesErrors } from "./rulesForm.ts";
import { checkRules, draftOf, errorsOfCode } from "./rulesForm.ts";
import type { IntakeRules, IntakeRulesInput } from "./rulesQueries.ts";
import { rulesQuery, saveRules } from "./rulesQueries.ts";
import { stillOffered } from "./styleChoices.ts";

interface RulesForm {
  draft: RulesDraft;
  change: (change: Partial<RulesDraft>) => void;
  /** A new object after every save that was refused, here or by the API. */
  errors: RulesErrors;
  /** Why the save failed, when no field is at fault. */
  formError: string | undefined;
  saved: boolean;
  isPending: boolean;
  submit: () => void;
}

interface Sent {
  input: IntakeRulesInput;
  draft: RulesDraft;
}

/**
 * What is typed, starting from the rules `loaded`. They change under it when a save answers that was sent before a
 * change of language, from the form this one replaced: it starts again from those, unless something is typed by then.
 */
function useRulesDraft(loaded: IntakeRules): [RulesDraft, Dispatch<SetStateAction<RulesDraft>>] {
  const [draft, setDraft] = useState(() => draftOf(loaded));
  const [start, setStart] = useState({ loaded, draft });
  if (loaded !== start.loaded) {
    const next = draftOf(loaded);
    setStart({ loaded, draft: next });
    setDraft(draft === start.draft ? next : draft);
  }
  return [draft, setDraft];
}

/** The rules as typed, starting from the ones `loaded`; "Guardar regras" sends every one of them. */
function useRulesForm(studioSlug: string, loaded: IntakeRules, catalogue: StyleGroupList): RulesForm {
  const queryClient = useQueryClient();
  const flight = useSingleFlight();
  const [draft, setDraft] = useRulesDraft(loaded);
  const [errors, setErrors] = useState<RulesErrors>({});
  /** The draft that the last save left: "saved" is said until it is not what is typed any more. */
  const [savedDraft, setSavedDraft] = useState<RulesDraft>();
  const save = useMutation({
    mutationFn: ({ input }: Sent) => saveRules(input),
    onSuccess: (rules, sent) => {
      // A change of language opens the form again from here. Once the page is left there is nothing to update.
      queryClient.setQueryData(rulesQuery(studioSlug).queryKey, (old) => (old === undefined ? undefined : rules));
      // As the API stored them, unless the owner has typed on meanwhile: then there is something to save again.
      const stored = draftOf(rules);
      setDraft((current) => (current === sent.draft ? stored : current));
      setSavedDraft(stored);
    },
    onError: (error) => {
      const code = codeOf(error);
      setErrors(errorsOfCode(code) ?? {});
      if (code === "invalid_style") {
        void queryClient.invalidateQueries({ queryKey: styleGroupsKey(studioSlug) });
      }
    },
    onSettled: flight.end,
  });
  useRecheckWhenLost(save.error);
  const { error, isPending, mutate, reset } = save;
  const change = useCallback(
    (next: Partial<RulesDraft>) => {
      setDraft((current) => ({ ...current, ...next }));
    },
    [setDraft],
  );
  const submit = useCallback(() => {
    if (!flight.begin()) {
      return;
    }
    const current = { ...draft, excludedStyleIds: stillOffered(draft.excludedStyleIds, catalogue) };
    const checked = checkRules(current);
    reset();
    setErrors(checked.errors);
    setDraft(current);
    if (checked.input === undefined) {
      flight.end();
      return;
    }
    mutate({ input: checked.input, draft: current });
  }, [catalogue, draft, flight, mutate, reset, setDraft]);
  const isOnField = errorsOfCode(codeOf(error)) !== undefined;
  const formError = error === null || isOnField || isStudioSwitch(error) ? undefined : m.rules_save_failed();
  return { draft, change, errors, formError, saved: draft === savedDraft, isPending, submit };
}

export type { RulesForm };
export { useRulesForm };
