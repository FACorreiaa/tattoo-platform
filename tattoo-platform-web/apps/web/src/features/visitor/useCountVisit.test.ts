import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { Page, Signal } from "./beacon.ts";
import { useCountVisit } from "./useCountVisit.ts";

// The beacons go to a spy: tests have no `navigator.sendBeacon` (noBeacons.ts).
const beacon = vi.hoisted(() => vi.fn<(slug: string, signal: Signal) => void>());
vi.mock(import("./beacon.ts"), () => ({ beacon }));

/** Opens a page and leaves it. */
function open(slug: string, page: Page): void {
  renderHook(() => {
    useCountVisit(slug, page);
  }).unmount();
}

describe(useCountVisit, () => {
  beforeEach(() => {
    beacon.mockClear();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    sessionStorage.clear();
  });

  it("counts a page once in a browser session, however often it is opened", () => {
    expect.assertions(1);

    open("demo", "studio_page");
    open("demo", "studio_page");

    expect(beacon.mock.calls).toStrictEqual([["demo", { kind: "studio_page" }]]);
  });

  it("counts each page and each studio on its own", () => {
    expect.assertions(1);

    open("demo", "studio_page");
    open("demo", "intake_open");
    open("demo", "booking_open");
    open("other", "studio_page");

    expect(beacon.mock.calls).toStrictEqual([
      ["demo", { kind: "studio_page" }],
      ["demo", { kind: "intake_open" }],
      ["demo", { kind: "booking_open" }],
      ["other", { kind: "studio_page" }],
    ]);
  });

  it("still counts in a browser that keeps nothing", () => {
    expect.assertions(1);

    vi.stubGlobal("sessionStorage", undefined);
    open("demo", "studio_page");

    expect(beacon).toHaveBeenCalledExactlyOnceWith("demo", { kind: "studio_page" });

    vi.unstubAllGlobals();
  });
});
