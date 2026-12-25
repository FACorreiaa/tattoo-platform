import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { setHostZone } from "@/testing/hostZone.ts";
import { offline, onceThen } from "@/testing/stubApi.ts";

import { APPOINTMENT, POLICIES, STUDIO_NAME, TOKEN } from "./bookingFixtures.ts";
import {
  appointment,
  CANCEL,
  MANAGE,
  openLink,
  press,
  refuse,
  setUp,
  STUDIO,
  tearDown,
  title,
  turning,
  zoneNote,
} from "./bookingHarness.ts";
import { ManagePage } from "./ManagePage.tsx";

/** Over an hour before the tests' now. */
const ENDED = { startsAt: "2027-01-04T07:00:00Z", endsAt: "2027-01-04T09:00:00Z", canCancel: false };
const NO_AFTERCARE = { ...POLICIES, aftercare: "" };

describe(ManagePage, () => {
  beforeEach(setUp);

  afterEach(tearDown);

  it.each([
    ["requested", { heading: m.manage_requested_title, body: m.manage_requested_body, buttons: 1 }],
    ["confirmed", { heading: m.manage_confirmed_title, body: m.manage_confirmed_body, buttons: 1 }],
    ["declined", { heading: m.manage_declined_title, body: m.manage_declined_body, buttons: 0 }],
    ["expired", { heading: m.manage_expired_title, body: m.manage_expired_body, buttons: 0 }],
    ["cancelled", { heading: m.manage_cancelled_title, body: m.manage_cancelled_body, buttons: 0 }],
    ["completed", { heading: m.manage_completed_title, body: m.manage_completed_body, buttons: 0 }],
    ["no_show", { heading: m.manage_no_show_title, body: m.manage_no_show_body, buttons: 0 }],
  ] as const)("has its own words for a session that is %s", async (status, { heading, body, buttons }) => {
    expect.assertions(3);

    await openLink({ [MANAGE]: appointment({ status, canCancel: buttons > 0 }) });

    expect(title()).toBe(heading());
    expect(screen.getByText(body())).toBeDefined();
    expect(screen.queryAllByRole("button", { name: /^Cancelar/u })).toHaveLength(buttons);
  });

  it("shows what, with whom, when, and the way to the studio", async () => {
    expect.assertions(4);

    await openLink();

    expect(screen.getByText("Fine line")).toBeDefined();
    expect(screen.getByText("Leonor Vaz")).toBeDefined();
    expect(screen.getByText("terça-feira, 5 de janeiro, 10:00 às 12:00")).toBeDefined();
    expect(screen.getByRole("link", { name: m.post_back({ studio: STUDIO_NAME }) })).toBeDefined();
  });

  it("has the policies before a session, and none about after it", async () => {
    expect.assertions(2);

    await openLink();
    // They come in a chunk of their own.
    await screen.findByRole("button", { name: m.offer_policies() });
    await press(m.offer_policies());

    expect(screen.getByText(POLICIES.cancellation)).toBeDefined();
    expect(screen.queryByText(POLICIES.aftercare)).toBeNull();
  });

  it("says whose time it is in New York, and leaves out an artist without a public name", async () => {
    expect.assertions(3);

    setHostZone("America/New_York");
    const { artistName: _artistName, ...rest } = APPOINTMENT;
    await openLink({ [MANAGE]: () => Response.json(rest) });

    expect(screen.getByText("terça-feira, 5 de janeiro, 10:00 às 12:00")).toBeDefined();
    expect(screen.getByText(zoneNote())).toBeDefined();
    expect(screen.queryByText(m.book_artist())).toBeNull();
  });

  it.each([
    [{ status: "requested", depositPaid: false }, /^50\s€$/u, 1],
    [{ status: "confirmed", depositPaid: true }, /pago/u, 1],
    [{ status: "confirmed", depositPaid: false }, /por pagar/u, 1],
    [{ status: "confirmed", depositCents: 0 }, /por pagar|pago/u, 0],
    [{ status: "expired", depositPaid: false }, /50/u, 0],
  ] as const)("says how the deposit stands: %o", async (patch, text, count) => {
    expect.assertions(1);

    await openLink({ [MANAGE]: appointment(patch) });

    expect(screen.queryAllByText(text)).toHaveLength(count);
  });

  it("says the same plain words for any link that opens nothing", async () => {
    expect.assertions(3);

    await openLink({ [MANAGE]: refuse(404, "appointment_not_found"), [STUDIO]: refuse(404, "studio_not_found") });

    expect(title()).toBe(m.manage_missing_title());
    expect(screen.getByText(m.manage_missing_body())).toBeDefined();
    expect(screen.getByRole("link", { name: m.manage_studio() }).getAttribute("href")).toBe("/demo");
  });

  it("offers to try again when it could not be read", async () => {
    expect.assertions(2);

    const session = turning(offline);
    await openLink({ [MANAGE]: session.handler });

    expect(title()).toBe(m.manage_failed_title());

    session.turn(appointment());
    await press(m.common_retry());

    expect(title()).toBe(m.manage_requested_title());
  });

  it("cancels only after a yes, and then says so", async () => {
    expect.assertions(4);

    const seen = await openLink({ [CANCEL]: appointment({ status: "cancelled", canCancel: false }) });
    await press(m.manage_cancel_request());

    expect(screen.getByRole("dialog", { name: m.manage_cancel_request_title() })).toBeDefined();
    expect(seen.some(({ key }) => key === CANCEL)).toBe(false);

    await press(m.manage_cancel_confirm());

    expect(title()).toBe(m.manage_cancelled_title());
    expect(document.activeElement?.tagName).toBe("H1");
  });

  it("does not claim that a cancellation without an answer failed, and can send it again", async () => {
    expect.assertions(2);

    await openLink({
      [MANAGE]: appointment({ status: "confirmed" }),
      [CANCEL]: onceThen(offline, appointment({ status: "cancelled", canCancel: false })),
    });
    await press(m.manage_cancel_session());
    await press(m.manage_cancel_confirm());

    expect(screen.getByRole("alert").textContent).toBe(m.manage_cancel_failed());

    await press(m.manage_cancel_confirm());

    expect(title()).toBe(m.manage_cancelled_title());
  });

  it("shows how the session stands when it can no longer be cancelled", async () => {
    expect.assertions(3);

    const session = turning(appointment());
    await openLink({ [MANAGE]: session.handler, [CANCEL]: refuse(409, "invalid_transition") });
    session.turn(appointment({ status: "expired", canCancel: false }));
    await press(m.manage_cancel_request());
    await press(m.manage_cancel_confirm());

    expect(title()).toBe(m.manage_expired_title());
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("alert").textContent).toBe(m.manage_cancel_over());
  });

  it("moves the focus to how the session stands when it is only too late to cancel", async () => {
    expect.assertions(3);

    const session = turning(appointment({ status: "confirmed" }));
    await openLink({ [MANAGE]: session.handler, [CANCEL]: refuse(409, "invalid_transition") });
    session.turn(appointment({ status: "confirmed", canCancel: false }));
    await press(m.manage_cancel_session());
    await press(m.manage_cancel_confirm());

    expect(title()).toBe(m.manage_confirmed_title());
    expect(screen.getByRole("alert").textContent).toBe(m.manage_cancel_over());
    expect(document.activeElement?.tagName).toBe("H1");
  });

  it("does not say that the studio counts on them once a confirmed session has ended", async () => {
    expect.assertions(2);

    // The studio has not said how it went.
    await openLink({
      [MANAGE]: appointment({
        status: "confirmed",
        startsAt: "2027-01-04T07:00:00Z",
        endsAt: "2027-01-04T09:00:00Z",
        canCancel: false,
      }),
    });

    expect(title()).toBe("A tua sessão");
    expect(screen.queryByText("A hora desta sessão já passou.")).not.toBeNull();
  });

  it.each([
    ["completed", { status: "completed" }],
    ["confirmed, and over", { status: "confirmed" }],
  ] as const)("shows how to look after the tattoo, open, once the session is %s", async (_what, patch) => {
    expect.assertions(3);

    const aftercare = "Lava com água morna.\nNão coces.";
    await openLink({
      [MANAGE]: appointment({ ...ENDED, ...patch, policies: { ...POLICIES, aftercare } }),
    });
    const heading = screen.getByRole("heading", { level: 2, name: "Cuidados depois da sessão" });
    const text = heading.nextElementSibling;

    expect(text?.textContent).toBe(aftercare);
    expect(text?.className).toContain("whitespace-pre-line");
    // Right after the facts, and before the policies of a session nobody has closed.
    expect(heading.parentElement?.previousElementSibling?.textContent).toContain("Leonor Vaz");
  });

  it.each([
    ["was missed", { ...ENDED, status: "no_show" }],
    ["was cancelled", { ...ENDED, status: "cancelled" }],
    ["is still to come", { status: "confirmed" }],
    ["is on", { ...ENDED, status: "confirmed", endsAt: "2027-01-04T10:00:01Z" }],
    ["is over, in a studio without that text", { ...ENDED, status: "completed", policies: NO_AFTERCARE }],
  ] as const)("has no aftercare when the session %s", async (_what, patch) => {
    expect.assertions(1);

    await openLink({ [MANAGE]: appointment(patch) });

    expect(screen.queryByText(m.policy_aftercare())).toBeNull();
  });

  it("says to wait after too many attempts", async () => {
    expect.assertions(1);

    await openLink({ [CANCEL]: refuse(429, "too_many_requests") });
    await press(m.manage_cancel_request());
    await press(m.manage_cancel_confirm());

    expect(screen.getByRole("alert").textContent).toBe(m.manage_cancel_too_many());
  });

  it("sends the token to nothing but the session's own reads, and asks to be kept out of searches and referrers", async () => {
    expect.assertions(4);

    const seen = await openLink();

    // Every request, but the two reads of the session (StrictMode runs effects twice), leaves the token out: its path,
    // its query and its body.
    expect(JSON.stringify(seen.filter(({ key }) => key !== MANAGE))).not.toContain(TOKEN);
    expect(new Set(seen.map(({ key }) => key))).toStrictEqual(new Set([MANAGE, "GET /public/studios/demo"]));
    expect(document.querySelector('meta[name="referrer"]')?.getAttribute("content")).toBe("same-origin");
    expect(document.querySelector('meta[name="robots"]')?.getAttribute("content")).toBe("noindex");
  });
});
