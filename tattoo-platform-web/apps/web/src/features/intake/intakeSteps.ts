import { m } from "@/paraglide/messages.js";

import { next, on } from "./intakeHarness.ts";

/** From the first step to the summary of the draft in the browser. */
async function goToSummary(): Promise<void> {
  for (const title of [m.intake_step_idea, m.intake_step_placement, m.intake_step_size, m.intake_step_contact]) {
    // oxlint-disable-next-line no-await-in-loop -- one step after the other
    await on(title());
    next();
  }
  await on(m.intake_step_summary());
}

export { goToSummary };
