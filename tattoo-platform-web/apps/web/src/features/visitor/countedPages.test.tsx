import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { openForm, setUp, tearDown } from "@/features/booking/bookingHarness.ts";
import { INTAKE, on, refuse, visit } from "@/features/intake/intakeHarness.ts";
import type { StudioPageLookup } from "@/features/studio/loadStudio.ts";
import { StudioRoute } from "@/features/studio/StudioRoute.tsx";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import type { Signal } from "./beacon.ts";

// The beacons go to a spy: tests have no `navigator.sendBeacon` (noBeacons.ts).
const beacon = vi.hoisted(() => vi.fn<(slug: string, signal: Signal) => void>());
vi.mock(import("./beacon.ts"), () => ({ beacon }));

/** A cold lazy import can take longer than a second on a busy machine. */
const LAZY_MS = 4000;

const STUDIO: StudioPageLookup = {
  found: true,
  studio: {
    slug: "demo",
    name: "Estúdio Tinta Demo",
    defaultLocale: "pt-PT",
    profile: { bio: "", links: [] },
    guestSpots: [],
  },
  posts: { items: [], applied: [], sort: "recent" },
};

function showStudio(lookup: StudioPageLookup): void {
  stubApi({ "GET /api/public/studios/demo/visitor": json(200, { known: false, consent: "unasked" }) });
  function Page(): ReturnType<typeof StudioRoute> {
    return <StudioRoute lookup={lookup} />;
  }
  renderRoutes({ "/demo": Page }, "/demo");
}

/** The count comes with the footer's late part. */
async function counted(): Promise<void> {
  await vi.waitFor(
    () => {
      if (beacon.mock.calls.length === 0) {
        throw new Error("nothing was counted");
      }
    },
    { timeout: LAZY_MS },
  );
}

describe("the public pages count that they were opened", () => {
  beforeEach(() => {
    beacon.mockClear();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
    sessionStorage.clear();
  });

  it("counts the studio's page, and not one that does not exist", async () => {
    expect.assertions(2);

    showStudio({ found: false });
    await screen.findByText(m.studio_not_found_title());

    expect(beacon).not.toHaveBeenCalled();

    cleanup();
    showStudio(STUDIO);
    await screen.findByRole("heading", { name: "Estúdio Tinta Demo" });

    await counted();

    expect(beacon).toHaveBeenCalledExactlyOnceWith("demo", { kind: "studio_page" });
  });

  it("counts the quote form once it is there to fill in", async () => {
    expect.assertions(2);

    visit({ [INTAKE]: refuse(500, "internal") });
    await on(m.intake_failed_title());

    expect(beacon).not.toHaveBeenCalled();

    cleanup();
    visit();
    await on(m.intake_step_idea());

    await counted();

    expect(beacon).toHaveBeenCalledExactlyOnceWith("demo", { kind: "intake_open" });
  });

  it("counts the booking form", async () => {
    expect.assertions(1);

    setUp();
    await openForm();

    await counted();

    expect(beacon).toHaveBeenCalledExactlyOnceWith("demo", { kind: "booking_open" });

    tearDown();
  });
});
