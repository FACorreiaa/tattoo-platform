import type { components } from "@tp/api-client";

import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

// A tattoo request's own terms, in the words the visitor's form and the console both use.

type BodySide = components["schemas"]["BodySide"];
type BodyView = components["schemas"]["BodyView"];
type Weekday = components["schemas"]["Weekday"];
type Zone = components["schemas"]["Zone"];

type Words = () => string;

/** In the contract's order, head to foot. */
const ZONES: readonly Zone[] = [
  "head_neck",
  "chest",
  "stomach",
  "ribs",
  "upper_back",
  "lower_back",
  "shoulder",
  "upper_arm",
  "forearm",
  "hand",
  "fingers",
  "hip",
  "thigh",
  "calf",
  "ankle_foot",
  "other",
];
const WEEKDAYS: readonly Weekday[] = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];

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

/** A Monday, which `WEEKDAYS` starts on: any week's names are every week's. */
const A_MONDAY = "2024-01-01T00:00:00Z";

function weekdayLabel(day: Weekday, style: "long" | "short"): string {
  const date = new Date(A_MONDAY);
  date.setUTCDate(date.getUTCDate() + WEEKDAYS.indexOf(day));
  return new Intl.DateTimeFormat(getLocale(), { weekday: style, timeZone: "UTC" }).format(date);
}

export type { BodySide, BodyView, Weekday, Zone };
export { SIDE_LABELS, VIEW_LABELS, WEEKDAYS, weekdayLabel, ZONE_LABELS, ZONES };
