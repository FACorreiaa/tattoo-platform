import { describe, expect, it } from "vite-plus/test";

import type { Zone } from "@/lib/intakeTerms.ts";
import { ZONES } from "@/lib/intakeTerms.ts";

import { VIEWS } from "./answers.ts";
import { zonesOf } from "./zones.ts";

/** Every value of the contract's `Zone`: a record, so the type check fails when one is added. */
const EVERY_ZONE: Readonly<Record<Zone, true>> = {
  head_neck: true,
  chest: true,
  stomach: true,
  ribs: true,
  upper_back: true,
  lower_back: true,
  shoulder: true,
  upper_arm: true,
  forearm: true,
  hand: true,
  fingers: true,
  hip: true,
  thigh: true,
  calf: true,
  ankle_foot: true,
  other: true,
};

describe(zonesOf, () => {
  it("offers every zone of the contract in at least one view", () => {
    expect(new Set(VIEWS.flatMap((view) => zonesOf(view)))).toStrictEqual(new Set(Object.keys(EVERY_ZONE)));
  });

  it("lists the contract's zones, each once", () => {
    expect([...ZONES].toSorted()).toStrictEqual(Object.keys(EVERY_ZONE).toSorted());
  });

  it("offers only what the view shows, each zone once, and a way out in every view", () => {
    expect(zonesOf("front")).toContain("chest");
    expect(zonesOf("front")).not.toContain("upper_back");
    expect(zonesOf("back")).toContain("upper_back");
    expect(zonesOf("back")).not.toContain("chest");

    for (const view of VIEWS) {
      expect(new Set(zonesOf(view)).size).toBe(zonesOf(view).length);
      expect(zonesOf(view).at(-1)).toBe("other");
    }
  });

  it("offers nothing before a view is chosen", () => {
    expect(zonesOf("")).toStrictEqual([]);
  });
});
