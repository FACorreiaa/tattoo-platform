import type { components } from "@tp/api-client";

import type { Zone } from "@/lib/intakeTerms.ts";

type PublicIntake = components["schemas"]["PublicIntake"];
type DeclineCode = "declined_style" | "declined_placement" | "declined_cover_up" | "declined_below_minimum";
/** The studio's hard no's, as `getPublicIntake` answers them: `styles` are the ones it does take. */
type DeclineRules = Pick<PublicIntake, "acceptsCoverUps" | "excludedZones" | "minSessionCents" | "styles">;

/** The answers a studio can refuse; one not given yet is never refused. */
interface DeclineRequest {
  styleId?: string | undefined;
  zone?: Zone | undefined;
  coverUp?: boolean | undefined;
  /** Left out for "ainda não sei". */
  budgetMaxCents?: number | undefined;
}

/**
 * The first hard no the answers meet, in the order style, placement, cover-up, budget; undefined when
 * there is none. The API's own `intake.Decline` judges the submit the same way: keep the two in step.
 */
function declineFor(rules: DeclineRules, request: DeclineRequest): DeclineCode | undefined {
  const { styleId, zone, coverUp = false, budgetMaxCents } = request;
  if (styleId !== undefined && !rules.styles.some(({ id }) => id === styleId)) {
    return "declined_style";
  }
  if (zone !== undefined && rules.excludedZones.includes(zone)) {
    return "declined_placement";
  }
  if (coverUp && !rules.acceptsCoverUps) {
    return "declined_cover_up";
  }
  if (budgetMaxCents !== undefined && budgetMaxCents < rules.minSessionCents) {
    return "declined_below_minimum";
  }
  return undefined;
}

export type { DeclineCode, DeclineRequest, DeclineRules, PublicIntake };
export { declineFor };
