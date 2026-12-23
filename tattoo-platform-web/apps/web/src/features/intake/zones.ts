import type { BodyView, Zone } from "@/lib/intakeTerms.ts";

/** The zones each view shows, head to foot; `other` is last in every one. */
const ZONES_BY_VIEW: Readonly<Record<BodyView, readonly Zone[]>> = {
  front: [
    "head_neck",
    "shoulder",
    "chest",
    "ribs",
    "stomach",
    "upper_arm",
    "forearm",
    "hand",
    "fingers",
    "hip",
    "thigh",
    "ankle_foot",
    "other",
  ],
  back: [
    "head_neck",
    "shoulder",
    "upper_back",
    "lower_back",
    "upper_arm",
    "forearm",
    "hand",
    "fingers",
    "hip",
    "thigh",
    "calf",
    "ankle_foot",
    "other",
  ],
  left: [
    "head_neck",
    "shoulder",
    "ribs",
    "upper_arm",
    "forearm",
    "hand",
    "fingers",
    "hip",
    "thigh",
    "calf",
    "ankle_foot",
    "other",
  ],
  right: [
    "head_neck",
    "shoulder",
    "ribs",
    "upper_arm",
    "forearm",
    "hand",
    "fingers",
    "hip",
    "thigh",
    "calf",
    "ankle_foot",
    "other",
  ],
};

/** The zones that can be pointed at in `view`; none before a view is chosen. */
function zonesOf(view: "" | BodyView): readonly Zone[] {
  return view === "" ? [] : ZONES_BY_VIEW[view];
}

export { zonesOf };
