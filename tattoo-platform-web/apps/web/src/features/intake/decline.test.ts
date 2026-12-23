import { describe, expect, it } from "vite-plus/test";

import type { DeclineRequest, DeclineRules } from "./decline.ts";
import { declineFor } from "./decline.ts";

const FINELINE = "00000000-0000-4000-8000-00000000000a";
const BLACKWORK = "00000000-0000-4000-8000-00000000000b";
/** Fine line is refused: `getPublicIntake` lists only the styles the studio takes. */
const RULES: DeclineRules = {
  styles: [{ id: BLACKWORK, name: "Blackwork" }],
  excludedZones: ["fingers"],
  acceptsCoverUps: false,
  minSessionCents: 8000,
};
const TAKES_COVER_UPS: DeclineRules = { styles: [], excludedZones: [], acceptsCoverUps: true, minSessionCents: 0 };

// The same table as the API's TestDecline (internal/features/intake/decline_test.go): keep the two in step.
describe(declineFor, () => {
  it.each<[string, DeclineRules, DeclineRequest, string | undefined]>([
    ["nothing refused", RULES, { styleId: BLACKWORK, zone: "forearm", budgetMaxCents: 9000 }, undefined],
    ["excluded style", RULES, { styleId: FINELINE, zone: "forearm" }, "declined_style"],
    ["no style", RULES, { zone: "forearm" }, undefined],
    ["excluded zone", RULES, { zone: "fingers" }, "declined_placement"],
    ["cover-up refused", RULES, { zone: "forearm", coverUp: true }, "declined_cover_up"],
    ["cover-up accepted", TAKES_COVER_UPS, { zone: "forearm", coverUp: true }, undefined],
    ["budget under the minimum", RULES, { zone: "forearm", budgetMaxCents: 5000 }, "declined_below_minimum"],
    ["budget at the minimum", RULES, { zone: "forearm", budgetMaxCents: 8000 }, undefined],
    ["budget not known", RULES, { zone: "forearm" }, undefined],
    [
      "style before zone",
      RULES,
      { styleId: FINELINE, zone: "fingers", coverUp: true, budgetMaxCents: 1 },
      "declined_style",
    ],
    ["zone before cover-up", RULES, { zone: "fingers", coverUp: true, budgetMaxCents: 1 }, "declined_placement"],
    ["cover-up before budget", RULES, { zone: "forearm", coverUp: true, budgetMaxCents: 1 }, "declined_cover_up"],
  ])("%s", (...[, rules, request, code]) => {
    expect(declineFor(rules, request)).toBe(code);
  });
});
