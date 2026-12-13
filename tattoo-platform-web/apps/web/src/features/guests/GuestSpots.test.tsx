import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { components } from "@tp/api-client";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { setActiveTenantId } from "@/lib/api.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { GuestSpots } from "./GuestSpots.tsx";

type Spot = components["schemas"]["GuestSpot"];

const TENANT_ID = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";

function spot(id: number, guestName: string, fields: Partial<Spot>): Spot {
  return {
    id: `20000000-0000-4000-8000-00000000000${id}`,
    userId: `10000000-0000-4000-8000-00000000000${id}`,
    guestName,
    email: `${guestName.toLowerCase()}@guest.test`,
    startsOn: "2027-01-12",
    endsOn: "2027-01-20",
    status: "confirmed",
    announce: false,
    access: "active",
    ...fields,
  };
}

const RITA = spot(1, "Rita", { startsOn: "2026-12-07", endsOn: "2026-12-14" });
const TOMAS = spot(2, "Tomas", { status: "invited", access: "upcoming", announce: true });
const UMA = spot(3, "Uma", { access: "upcoming", startsOn: "2027-02-01", endsOn: "2027-02-05" });
const VERA = spot(4, "Vera", { access: "ended", startsOn: "2026-10-12", endsOn: "2026-10-20" });
const XANA = spot(5, "Xana", { status: "cancelled", access: "cancelled" });
const ALL = [RITA, TOMAS, UMA, VERA, XANA];
const LIST = "GET /guest-spots";

function Page(): ReactElement {
  return <GuestSpots studioSlug="demo" />;
}

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  renderRoutes({ "/app/guests": Page }, "/app/guests");
  return seen;
}

function namesIn(group: string): string[] {
  const region = screen.getByRole("region", { name: group });
  return within(region)
    .getAllByRole("listitem")
    .map((row) => row.querySelector("[data-slot=guest-name]")?.textContent ?? "");
}

describe(GuestSpots, () => {
  afterEach(() => {
    cleanup();
    setActiveTenantId(undefined);
    vi.unstubAllGlobals();
  });

  it("groups the spots as happening now, upcoming and past, by their access", async () => {
    expect.assertions(3);

    show({ [LIST]: json(200, { items: ALL, total: ALL.length }) });
    await screen.findByRole("region", { name: m.guests_group_active() });

    expect(namesIn(m.guests_group_active())).toStrictEqual(["Rita"]);
    expect(namesIn(m.guests_group_upcoming())).toStrictEqual(["Tomas", "Uma"]);
    expect(namesIn(m.guests_group_past())).toStrictEqual(["Vera", "Xana"]);
  });

  it("shows each spot's days, email and status", async () => {
    expect.assertions(4);

    show({ [LIST]: json(200, { items: ALL, total: ALL.length }) });
    const upcoming = await screen.findByRole("region", { name: m.guests_group_upcoming() });
    const [tomas] = within(upcoming).getAllByRole("listitem");

    expect(tomas?.textContent).toContain(formatSpotDates(TOMAS));
    expect(tomas?.textContent).toContain("tomas@guest.test");
    expect(tomas?.textContent).toContain(m.guest_status_invited());
    expect(tomas?.textContent).toContain(m.guest_announced());
  });

  it("offers Cancelar on current and upcoming spots, never on past ones", async () => {
    expect.assertions(2);

    show({ [LIST]: json(200, { items: ALL, total: ALL.length }) });
    const past = await screen.findByRole("region", { name: m.guests_group_past() });

    expect(within(past).queryAllByRole("button")).toHaveLength(0);
    expect(screen.getAllByRole("button", { name: /^Cancelar/u })).toHaveLength(3);
  });

  it("cancels through the API with the studio header, then reloads the list", async () => {
    // waitFor retries its assertion, so the count is not fixed.
    expect.hasAssertions();

    const headers: (string | null)[] = [];
    setActiveTenantId(TENANT_ID);
    const seen = show({
      [LIST]: onceThen(
        json(200, { items: ALL, total: 5 }),
        json(200, { items: [{ ...RITA, status: "cancelled", access: "cancelled" }], total: 1 }),
      ),
      [`POST /guest-spots/${RITA.id}/cancel`]: (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return Response.json({ ...RITA, status: "cancelled", access: "cancelled" });
      },
    });
    fireEvent.click(await screen.findByRole("button", { name: m.guest_cancel_named({ name: "Rita" }) }));

    await waitFor(() => {
      expect(seen.filter(({ key }) => key === LIST)).toHaveLength(2);
    });
    await screen.findByRole("region", { name: m.guests_group_past() });

    expect(headers).toStrictEqual([TENANT_ID]);
    expect(namesIn(m.guests_group_past())).toStrictEqual(["Rita"]);
  });

  it("says so when cancelling fails", async () => {
    expect.assertions(1);

    show({
      [LIST]: json(200, { items: [RITA], total: 1 }),
      [`POST /guest-spots/${RITA.id}/cancel`]: json(500, { code: "internal", message: "x" }),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.guest_cancel_named({ name: "Rita" }) }));

    await expect(screen.findByText(m.guest_cancel_failed())).resolves.toBeDefined();
  });

  it("says in one sentence when no artist has been invited yet", async () => {
    expect.assertions(2);

    show({ [LIST]: json(200, { items: [], total: 0 }) });

    await expect(screen.findByText(m.guests_empty())).resolves.toBeDefined();
    expect(screen.queryByRole("region")).toBeNull();
  });
});
