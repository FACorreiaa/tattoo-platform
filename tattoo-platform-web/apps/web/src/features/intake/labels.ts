import type { Visitor } from "@/features/visitor/getVisitor.ts";
import { formatCents } from "@/lib/euros.ts";
import type { Weekday, Zone } from "@/lib/intakeTerms.ts";
import { WEEKDAYS, weekdayLabel, ZONE_LABELS } from "@/lib/intakeTerms.ts";
import { m } from "@/paraglide/messages.js";
import type { ChipOption } from "@/ui/ChipGroup.tsx";

import type { Source } from "./answers.ts";
import type { DeclineCode } from "./decline.ts";
import type { ScreenId } from "./steps.ts";

type Words = () => string;

const SOURCE_LABELS: Readonly<Record<Source, Words>> = {
  instagram: m.intake_source_instagram,
  referral: m.intake_source_referral,
  walk_in: m.intake_source_walk_in,
  website: m.intake_source_website,
  event: m.intake_source_event,
  other: m.intake_source_other,
};

const YES_NO_LABELS: Readonly<Record<"no" | "yes", Words>> = { yes: m.intake_yes, no: m.intake_no };

const SCREEN_TITLES: Readonly<Record<ScreenId, Words>> = {
  style: m.intake_step_style,
  idea: m.intake_step_idea,
  placement: m.intake_step_placement,
  size: m.intake_step_size,
  contact: m.intake_step_contact,
  summary: m.intake_step_summary,
};

/** The screen's title; a client the studio knows is greeted instead of asked for a contact. */
function titleOf(screen: ScreenId, client: Visitor | undefined): string {
  if (screen !== "contact" || client === undefined) {
    return SCREEN_TITLES[screen]();
  }
  const { firstName } = client;
  return firstName === undefined ? m.intake_known_hello_nameless() : m.intake_known_hello({ name: firstName });
}

/** `values` as chips or options, in the page's language. */
function optionsOf<Value extends string>(
  values: readonly Value[],
  labels: Readonly<Record<Value, Words>>,
): readonly ChipOption<Value>[] {
  return values.map((value) => ({ value, label: labels[value]() }));
}

/** The days as chips: "seg.", "ter.", from the browser's own calendar words. */
function weekdayOptions(): readonly ChipOption<Weekday>[] {
  return WEEKDAYS.map((value) => ({ value, label: weekdayLabel(value, "short") }));
}

/** Why the studio says no, in plain words. */
function declineReason(
  code: DeclineCode,
  { zone, minSessionCents }: { zone: "" | Zone; minSessionCents: number },
): string {
  const reasons: Readonly<Record<DeclineCode, Words>> = {
    declined_style: m.intake_declined_style,
    declined_placement: () => m.intake_declined_placement({ zone: zone === "" ? "" : ZONE_LABELS[zone]() }),
    declined_cover_up: m.intake_declined_cover_up,
    declined_below_minimum: () => m.intake_declined_below_minimum({ amount: formatCents(minSessionCents) }),
  };
  return reasons[code]();
}

export { declineReason, optionsOf, SCREEN_TITLES, SOURCE_LABELS, titleOf, weekdayOptions, YES_NO_LABELS };
