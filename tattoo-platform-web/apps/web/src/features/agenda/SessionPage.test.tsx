import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { json } from "@/testing/stubApi.ts";

import { session } from "./agendaFixtures.ts";
import { plain } from "./agendaHarness.ts";
import { openAgenda, reading, READ_SESSION, SESSION_PATH } from "./agendaPagesHarness.ts";
import { SessionPage } from "./SessionPage.tsx";
import { pinClock } from "./settingsHarness.ts";

/** Every fact on the page: what its label says, and the value beside it. */
function facts(): Record<string, string> {
  const labels = [...document.querySelectorAll("dt")];
  return Object.fromEntries(labels.map((label) => [label.textContent, plain(label.nextElementSibling?.textContent)]));
}

describe(SessionPage, () => {
  beforeEach(pinClock);

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("says who, when in the studio, what for and how much", async () => {
    expect.assertions(2);

    openAgenda(SESSION_PATH);
    await screen.findByRole("heading", { level: 1, name: "Rita Visitante" });

    expect(screen.getByText(m.agenda_status_confirmed())).toBeDefined();
    expect(facts()).toMatchObject({
      [m.session_when()]: "segunda-feira, 4 de janeiro, 11:00 – 12:00",
      [m.session_service_label()]: "Flash pequeno",
      [m.session_price()]: "80 €",
      [m.session_deposit()]: "20 €",
    });
  });

  it.each([SESSION_PATH, "/app/agenda/new"])(
    "does not mark the way back to the agenda as current at %s",
    async (path) => {
      expect.assertions(2);

      openAgenda(path);
      const back = await screen.findByRole("link", { name: m.session_back() });

      expect(back.getAttribute("href")).toBe("/app/agenda");
      expect(back.getAttribute("aria-current")).toBeNull();
    },
  );

  it("says that a price is a starting one, or still to be agreed", async () => {
    expect.assertions(2);

    openAgenda(SESSION_PATH, { routes: reading({ priceFrom: true, priceCents: 45_000 }) });
    await screen.findByRole("heading", { level: 1 });

    expect(facts()[m.session_price()]).toBe("desde 450 €");

    cleanup();
    openAgenda(SESSION_PATH, { routes: { [READ_SESSION]: json(200, { ...session(), priceCents: undefined }) } });
    await screen.findByRole("heading", { level: 1 });

    expect(facts()[m.session_price()]).toBe(m.session_price_none());
  });

  it.each(["appointment_not_found", "invalid_request"])("says that there is no such session (%s)", async (code) => {
    expect.assertions(2);

    openAgenda(SESSION_PATH, { routes: { [READ_SESSION]: json(404, { code, message: "" }) } });

    await expect(screen.findByText(m.session_not_found())).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.common_retry() })).toBeNull();
  });
});
