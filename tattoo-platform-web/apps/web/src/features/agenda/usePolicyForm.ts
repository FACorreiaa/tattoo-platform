import { useQueryClient } from "@tanstack/react-query";

import { codeOf } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { PolicyDraft, PolicyErrors } from "./policyForm.ts";
import { checkPolicies, draftOfPolicies } from "./policyForm.ts";
import type { Policies, PolicyChanges } from "./policyQueries.ts";
import { policiesQuery, savePolicies } from "./policyQueries.ts";
import type { DraftForm } from "./useDraftForm.ts";
import { useDraftForm } from "./useDraftForm.ts";

/** The policies as typed. `policies` changes only when this form saves. */
function usePolicyForm(studioSlug: string, policies: Policies): DraftForm<PolicyDraft, PolicyErrors, Policies> {
  const queryClient = useQueryClient();
  return useDraftForm<PolicyDraft, PolicyErrors, PolicyChanges, Policies>({
    start: draftOfPolicies(policies),
    check: (draft) => checkPolicies(draft, policies),
    send: savePolicies,
    // `invalid_policy` does not say which one it is about.
    refused: () => undefined,
    onSaved: (stored) => {
      queryClient.setQueryData(policiesQuery(studioSlug).queryKey, stored);
      return draftOfPolicies(stored);
    },
    failed: (error) => (codeOf(error) === "invalid_policy" ? m.policy_error() : m.agenda_save_failed()),
  });
}

export { usePolicyForm };
