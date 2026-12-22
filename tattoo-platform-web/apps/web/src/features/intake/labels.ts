import type { Visitor } from "@/features/visitor/useVisitor.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import type { ChipOption } from "@/ui/ChipGroup.tsx";

import { formatCents } from "./amounts.ts";
import type { BodySide, BodyView, Source, Weekday, Zone } from "./answers.ts";
import { WEEKDAYS } from "./answers.ts";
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

const VIEW_LABELS: Readonly<Record<BodyView, Words>> = {
  front: m.intake_view_front,
  back: m.intake_view_back,
  left: m.intake_view_left,
  right: m.intake_view_right,
};

const SIDE_LABELS: Readonly<Record<BodySide, Words>> = {
  left: m.intake_side_left,
  right: m.intake_side_right,
  center: m.intake_side_center,
};

const ZONE_LABELS: Readonly<Record<Zone, Words>> = {
  head_neck: m.intake_zone_head_neck,
  chest: m.intake_zone_chest,
  stomach: m.intake_zone_stomach,
  ribs: m.intake_zone_ribs,
  upper_back: m.intake_zone_upper_back,
  lower_back: m.intake_zone_lower_back,
  shoulder: m.intake_zone_shoulder,
  upper_arm: m.intake_zone_upper_arm,
  forearm: m.intake_zone_forearm,
  hand: m.intake_zone_hand,
  fingers: m.intake_zone_fingers,
  hip: m.intake_zone_hip,
  thigh: m.intake_zone_thigh,
  calf: m.intake_zone_calf,
  ankle_foot: m.intake_zone_ankle_foot,
  other: m.intake_zone_other,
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

/** A Monday, which `WEEKDAYS` starts on: any week's names are every week's. */
const A_MONDAY = "2024-01-01T00:00:00Z";

function weekdayLabel(day: Weekday, style: "long" | "short"): string {
  const date = new Date(A_MONDAY);
  date.setUTCDate(date.getUTCDate() + WEEKDAYS.indexOf(day));
  return new Intl.DateTimeFormat(getLocale(), { weekday: style, timeZone: "UTC" }).format(date);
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

export {
  declineReason,
  optionsOf,
  SCREEN_TITLES,
  SIDE_LABELS,
  SOURCE_LABELS,
  titleOf,
  VIEW_LABELS,
  weekdayLabel,
  weekdayOptions,
  YES_NO_LABELS,
  ZONE_LABELS,
};
