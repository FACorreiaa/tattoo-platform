import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { OFFER } from "@/features/booking/bookingFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { GuestSpots } from "./GuestSpots.tsx";
import type { PublicStudio, StudioPageLookup } from "./loadStudio.ts";
import { StudioRoute } from "./StudioRoute.tsx";

const RITA = { artistId: "7b2f3a52-6d5e-4a80-9d0f-0d1f7a2f0009", name: "Rita Ink" };
const FIRST = { ...RITA, startsOn: "2027-01-12", endsOn: "2027-01-20" };
const SECOND = { ...RITA, startsOn: "2027-03-02", endsOn: "2027-03-05" };
const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [FIRST, SECOND],
};

const LOOKUP: StudioPageLookup = { found: true, studio: STUDIO, posts: { items: [], applied: [], sort: "recent" } };

function Page(): ReturnType<typeof StudioRoute> {
  return <StudioRoute lookup={LOOKUP} />;
}

/** The guest spots of the studio's page, whose offer is `booking`. */
function open(booking: Handler): Promise<HTMLElement> {
  stubApi({ "GET /public/studios/demo/booking": booking });
  renderRoutes({ "/demo": Page }, "/demo");
  return screen.findByRole("list", { name: m.studio_guest_spots_label() });
}

function describedBy(link: HTMLElement): string | null | undefined {
  return document.querySelector(`[id="${link.getAttribute("aria-describedby")}"]`)?.textContent;
}

describe(GuestSpots, () => {
  beforeEach(async () => {
    // The late part, here already: how long a chunk takes to load is not what these tests are about.
    await import("./GuestAsk.tsx");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("asks a guest who takes bookings for a time", async () => {
    expect.assertions(1);

    const artists = [...OFFER.artists, { id: RITA.artistId, displayName: RITA.name }];
    const spots = await open(json(200, { ...OFFER, artists }));
    const links = await within(spots).findAllByRole("link", { name: m.offer_book() });

    expect(links.map((link) => link.getAttribute("href"))).toStrictEqual([
      `/demo/book?artist=${RITA.artistId}`,
      `/demo/book?artist=${RITA.artistId}`,
    ]);
  });

  it.each([
    ["others take bookings", json(200, OFFER)],
    ["there is no offer", json(500, { code: "internal", message: "x" })],
  ])("asks them for a quote while %s, and says whose it is", async (_when, booking) => {
    expect.assertions(2);

    const spots = await open(booking);
    const links = await within(spots).findAllByRole("link", { name: m.intake_ask() });

    expect(links.map((link) => link.getAttribute("href"))).toStrictEqual([
      `/demo/intake?artist=${RITA.artistId}`,
      `/demo/intake?artist=${RITA.artistId}`,
    ]);
    expect(links.map((link) => describedBy(link))).toStrictEqual([
      m.studio_guest_name({ name: RITA.name }),
      m.studio_guest_name({ name: RITA.name }),
    ]);
  });
});
