import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { components } from "@tp/api-client";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { setActiveTenantId } from "@/lib/api.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { held, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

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

const RITA_CANCELLED = { ...RITA, status: "cancelled", access: "cancelled" } as const;
const CANCEL = `POST /guest-spots/${RITA.id}/cancel`;
const CANCEL_RITA = m.guest_cancel_named({ name: "Rita" });
const CANCELLABLE: Routes = { [LIST]: json(200, { items: [RITA], total: 1 }) };

function show(routes: Routes, onSessionLost?: () => void): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  function Page(): ReactElement {
    return <GuestSpots studioSlug="demo" onSessionLost={onSessionLost} />;
  }
  renderRoutes({ "/app/guests": Page }, "/app/guests");
  return seen;
}

/** Presses Rita's "Cancelar". While the dialog is open, the page behind it is hidden from role queries. */
async function openDialog(): Promise<HTMLElement> {
  fireEvent.click(await screen.findByRole("button", { name: CANCEL_RITA }));
  return screen.findByRole("dialog");
}

function confirmIn(dialog: HTMLElement): void {
  fireEvent.click(within(dialog).getByRole("button", { name: m.guest_cancel_confirm() }));
}

function pressEscape(dialog: HTMLElement): void {
  fireEvent.keyDown(dialog, { key: "Escape" });
}

async function dialogGone(): Promise<void> {
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
}

function cancelsIn(seen: ReturnType<typeof stubApi>): number {
  return seen.filter(({ key }) => key === CANCEL).length;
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

  it("marks an unanswered invitation and a confirmed spot, and leaves the past ones plain", async () => {
    expect.assertions(4);

    show({ [LIST]: json(200, { items: ALL, total: ALL.length }) });
    const upcoming = await screen.findByRole("region", { name: m.guests_group_upcoming() });
    const past = screen.getByRole("region", { name: m.guests_group_past() });

    expect(within(upcoming).getByText(m.guest_status_invited()).dataset["variant"]).toBe("warning");
    expect(within(upcoming).getByText(m.guest_status_confirmed()).dataset["variant"]).toBe("success");
    expect(within(past).getByText(m.guest_status_ended()).dataset["variant"]).toBe("secondary");
    expect(within(past).getByText(m.guest_status_cancelled()).dataset["variant"]).toBe("secondary");
  });

  it("offers Cancelar on current and upcoming spots, never on past ones", async () => {
    expect.assertions(2);

    show({ [LIST]: json(200, { items: ALL, total: ALL.length }) });
    const past = await screen.findByRole("region", { name: m.guests_group_past() });

    expect(within(past).queryAllByRole("button")).toHaveLength(0);
    expect(screen.getAllByRole("button", { name: /^Cancelar/u })).toHaveLength(3);
  });

  it("asks first: the row's button opens a dialog and sends nothing", async () => {
    expect.assertions(3);

    const seen = show(CANCELLABLE);
    const dialog = await openDialog();

    expect(within(dialog).getByRole("heading", { name: m.guest_cancel_title({ name: "Rita" }) })).toBeDefined();
    expect(within(dialog).getByText(m.guest_cancel_body())).toBeDefined();
    expect(cancelsIn(seen)).toBe(0);
  });

  it("cancels once confirmed, with the studio header, then reloads the list", async () => {
    // waitFor retries its assertion, so the count is not fixed.
    expect.hasAssertions();

    const headers: (string | null)[] = [];
    setActiveTenantId(TENANT_ID);
    const seen = show({
      [LIST]: onceThen(json(200, { items: ALL, total: 5 }), json(200, { items: [RITA_CANCELLED], total: 1 })),
      [CANCEL]: (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return Response.json(RITA_CANCELLED);
      },
    });
    confirmIn(await openDialog());
    await dialogGone();

    expect(seen.filter(({ key }) => key === LIST)).toHaveLength(2);
    expect(headers).toStrictEqual([TENANT_ID]);
    expect(namesIn(m.guests_group_past())).toStrictEqual(["Rita"]);
  });

  it.each([
    ["the past group was already there", [RITA, VERA], [RITA_CANCELLED, VERA]],
    ["it is the first past spot", [RITA], [RITA_CANCELLED]],
  ])("moves focus to the past group's heading once cancelled, when %s", async (_when, before, after) => {
    expect.hasAssertions();

    show({
      [LIST]: onceThen(
        json(200, { items: before, total: before.length }),
        json(200, { items: after, total: after.length }),
      ),
      [CANCEL]: json(200, RITA_CANCELLED),
    });
    confirmIn(await openDialog());
    await dialogGone();
    // Radix gives focus back a tick after the dialog goes: let it, so it cannot take the heading's focus later.
    await pause(50);

    expect(document.activeElement).toBe(screen.getByRole("heading", { name: m.guests_group_past() }));
  });

  it.each([
    [
      "the dismiss button",
      (dialog: HTMLElement): void => {
        fireEvent.click(within(dialog).getByRole("button", { name: m.guest_cancel_keep() }));
      },
    ],
    ["Escape", pressEscape],
  ])("sends nothing and gives focus back when dismissed with %s", async (_how, dismiss) => {
    expect.hasAssertions();

    const seen = show(CANCELLABLE);
    dismiss(await openDialog());
    await dialogGone();

    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("button", { name: CANCEL_RITA }));
    });

    expect(cancelsIn(seen)).toBe(0);
  });

  it("says in the dialog when cancelling fails, and starts clean when opened again", async () => {
    // waitFor retries its assertion, so the count is not fixed.
    expect.hasAssertions();

    show({ ...CANCELLABLE, [CANCEL]: json(500, { code: "internal", message: "x" }) });
    const dialog = await openDialog();
    confirmIn(dialog);

    await expect(within(dialog).findByText(m.guest_cancel_failed())).resolves.toBeDefined();
    expect(screen.getByRole("dialog")).toBe(dialog);

    pressEscape(dialog);
    await dialogGone();
    const again = await openDialog();

    expect(within(again).queryByText(m.guest_cancel_failed())).toBeNull();
  });

  it("cannot be dismissed while the request is on its way", async () => {
    expect.hasAssertions();

    const answer = held();
    show({ ...CANCELLABLE, [CANCEL]: answer.handler });
    const dialog = await openDialog();
    confirmIn(dialog);
    await waitFor(() => {
      expect(within(dialog).getByRole("button", { name: m.guest_cancel_confirm() }).getAttribute("aria-busy")).toBe(
        "true",
      );
    });
    pressEscape(dialog);
    fireEvent.click(within(dialog).getByRole("button", { name: m.guest_cancel_keep() }));
    await pause(50);

    expect(screen.getByRole("dialog")).toBe(dialog);

    answer.release(Response.json({ code: "internal", message: "x" }, { status: 500 }));

    await expect(within(dialog).findByText(m.guest_cancel_failed())).resolves.toBeDefined();
  });

  it("closes without a message of its own when the studio was switched in another tab", async () => {
    expect.hasAssertions();

    show({ ...CANCELLABLE, [CANCEL]: json(409, { code: "studio_changed", message: "x" }) });
    confirmIn(await openDialog());
    await dialogGone();

    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByText(m.guest_cancel_failed())).toBeNull();
  });

  it("closes and has the session rechecked when it was lost", async () => {
    expect.hasAssertions();

    const lost = vi.fn<() => void>();
    show({ ...CANCELLABLE, [CANCEL]: json(401, { code: "unauthenticated", message: "x" }) }, lost);
    confirmIn(await openDialog());
    await dialogGone();

    expect(lost).toHaveBeenCalledTimes(1);
  });

  it("says in one sentence when no artist has been invited yet", async () => {
    expect.assertions(2);

    show({ [LIST]: json(200, { items: [], total: 0 }) });

    await expect(screen.findByText(m.guests_empty())).resolves.toBeDefined();
    expect(screen.queryByRole("region")).toBeNull();
  });
});
