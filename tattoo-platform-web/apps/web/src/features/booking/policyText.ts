import type { components } from "@tp/api-client";

import { m } from "@/paraglide/messages.js";

type StudioPolicies = components["schemas"]["StudioPolicies"];
type PolicyText = [title: string, text: string];

/** The policies that say something, each with its title, in the order a visitor needs them. */
function shownPolicies(policies: StudioPolicies, hasAftercare: boolean): PolicyText[] {
  const { deposit, cancellation, minAge, preCare, aftercare } = policies;
  const all: PolicyText[] = [
    [m.policy_deposit(), deposit],
    [m.policy_cancellation(), cancellation],
    [m.policy_min_age(), minAge === 0 ? "" : m.offer_min_age({ age: String(minAge) })],
    [m.policy_pre_care(), preCare],
    [m.policy_aftercare(), hasAftercare ? aftercare : ""],
  ];
  return all.filter(([, text]) => text !== "");
}

/** Whether the studio wrote any of the policies shown here. */
function hasPolicies(policies: StudioPolicies | undefined, hasAftercare = false): policies is StudioPolicies {
  return policies !== undefined && shownPolicies(policies, hasAftercare).length > 0;
}

export type { StudioPolicies };
export { hasPolicies, shownPolicies };
