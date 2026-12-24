import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Handler } from "@/testing/stubApi.ts";
import { offline, stubApi } from "@/testing/stubApi.ts";

import { BY_QUOTE, OFFER, ONLINE, POLICIES } from "./bookingFixtures.ts";
import { BOOKING, offer, press, refuse, settle } from "./bookingHarness.ts";
import { Offer } from "./Offer.tsx";

const PAGE = "Página do estúdio";

function Page(): ReturnType<typeof Offer> {
  return (
    <>
      <h1>{PAGE}</h1>
      <Offer slug="demo" />
    </>
  );
}

async function show(answer: Handler): Promise<void> {
  stubApi({ [BOOKING]: answer });
  renderRoutes({ "/demo": Page }, "/demo");
  await screen.findByRole("heading", { name: PAGE });
  await settle();
}

/** Every link's name and address. */
function links(): (string | null)[][] {
  return screen.queryAllByRole("link").map((link) => [link.getAttribute("aria-label"), link.getAttribute("href")]);
}

describe(Offer, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("offers to book what can be booked online, and a quote for the rest", async () => {
    expect.assertions(4);

    await show(offer());

    expect(links()).toStrictEqual([
      [m.offer_book_named({ service: ONLINE.name }), `/demo/book?service=${ONLINE.id}`],
      [m.offer_ask_named({ service: BY_QUOTE.name }), "/demo/intake"],
    ]);
    expect(screen.getByText(ONLINE.description)).toBeDefined();
    expect(screen.getByText(/^desde 150\s€ · 2\sh · Sinal de 50\s€$/u)).toBeDefined();
    expect(screen.getByText(/^150\s€ · 2\sh$/u)).toBeDefined();
  });

  it.each([
    ["booking is off", { open: false, artists: [] }],
    ["no artist takes bookings", { artists: [] }],
  ])("keeps the services and the policies when %s, with only quotes to ask for", async (_what, patch) => {
    expect.assertions(3);

    await show(offer(patch));

    expect(links().map(([, href]) => href)).toStrictEqual(["/demo/intake", "/demo/intake"]);

    await press(m.offer_policies());

    expect(screen.getByText(POLICIES.deposit)).toBeDefined();
    expect(screen.getByText(m.offer_min_age({ age: "18" }))).toBeDefined();
  });

  it("leaves out a policy the studio did not write", async () => {
    expect.assertions(3);

    await show(offer({ policies: { ...POLICIES, deposit: "", minAge: 0, aftercare: "" } }));
    await press(m.offer_policies());

    expect(screen.queryByRole("heading", { name: m.policy_deposit() })).toBeNull();
    expect(screen.queryByRole("heading", { name: m.policy_min_age() })).toBeNull();
    expect(screen.getByRole("heading", { name: m.policy_pre_care() })).toBeDefined();
  });

  it.each([
    ["has nothing to show", () => Response.json({ ...OFFER, services: [], policies: undefined })],
    ["could not be read", offline],
    ["is not there", refuse(404, "studio_not_found")],
  ])("adds nothing to the page when the offer %s", async (_what, answer) => {
    expect.assertions(2);

    await show(answer);

    expect(screen.queryAllByRole("heading")).toHaveLength(1);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
