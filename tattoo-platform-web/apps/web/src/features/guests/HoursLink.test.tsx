import { cleanup, screen } from "@testing-library/react";
import type { components } from "@tp/api-client";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { GuestSpots } from "./GuestSpots.tsx";
import { HoursLink } from "./HoursLink.tsx";

type Spot = components["schemas"]["GuestSpot"];

function spot(guestName: string, access: Spot["access"]): Spot {
  return {
    id: `spot-${guestName}`,
    userId: `user-${guestName}`,
    guestName,
    email: `${guestName}@guest.test`,
    startsOn: "2027-01-12",
    endsOn: "2027-01-20",
    status: "confirmed",
    announce: true,
    access,
  };
}

function Page(): ReactElement {
  return <GuestSpots studioSlug="demo" />;
}

describe(HoursLink, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("leads to the hours of every guest who is here or still to come", async () => {
    expect.assertions(1);

    const items = [spot("Rita", "active"), spot("Tomas", "upcoming"), spot("Vera", "ended")];
    stubApi({ "GET /guest-spots": json(200, { items, total: items.length }) });
    renderRoutes({ "/app/guests": Page }, "/app/guests");
    await screen.findByText("Vera");

    expect(
      screen.getAllByRole("link").map((link) => [link.getAttribute("aria-label"), link.getAttribute("href")]),
    ).toStrictEqual([
      [m.guest_hours_named({ name: "Rita" }), "/app/agenda/settings?artist=user-Rita"],
      [m.guest_hours_named({ name: "Tomas" }), "/app/agenda/settings?artist=user-Tomas"],
    ]);
  });
});
