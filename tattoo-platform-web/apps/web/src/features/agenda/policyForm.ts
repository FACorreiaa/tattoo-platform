import { characterCount } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";

import type { Policies, PolicyChanges } from "./policyQueries.ts";
import type { Checked } from "./useDraftForm.ts";
import { within } from "./wholeNumber.ts";

// The API's limits (`internal/features/agenda/policies.go`).
const MAX_TEXT = 2000;
const MAX_AGE = 99;
const TEXTS = ["deposit", "cancellation", "preCare", "aftercare"] as const;

/** The policies as they are typed. */
interface PolicyDraft extends Record<(typeof TEXTS)[number], string> {
  /** Blank for none. */
  minAge: string;
}

type PolicyErrors = Partial<PolicyDraft>;

function draftOfPolicies({ deposit, cancellation, minAge, preCare, aftercare }: Policies): PolicyDraft {
  return { deposit, cancellation, minAge: minAge === 0 ? "" : String(minAge), preCare, aftercare };
}

/** What changed since the policies were `read`, or what is wrong with it. */
function checkPolicies(draft: PolicyDraft, read: Policies): Checked<PolicyErrors, PolicyChanges> {
  const errors: PolicyErrors = {};
  const input: PolicyChanges = {};
  for (const field of TEXTS) {
    const text = draft[field].trim();
    if (characterCount(text) > MAX_TEXT) {
      errors[field] = m.policy_error_text();
    } else if (text !== read[field]) {
      input[field] = text;
    }
  }
  const minAge = draft.minAge.trim() === "" ? 0 : within(draft.minAge, 0, MAX_AGE);
  if (minAge === undefined) {
    errors.minAge = m.policy_error_min_age();
  } else if (minAge !== read.minAge) {
    input.minAge = minAge;
  }
  return Object.keys(errors).length > 0 ? { errors } : { errors, input };
}

export type { PolicyDraft, PolicyErrors };
export { checkPolicies, draftOfPolicies };
