import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { SeenRequest } from "@/testing/stubApi.ts";
import { empty, json, pause, stubApi } from "@/testing/stubApi.ts";

import { ConsoleNav } from "./ConsoleNav.tsx";
import { navGroups } from "./navItems.ts";

// "Pedidos" in the navigation, and how many requests are new.
const INTAKE_ID = "80000000-0000-4000-8000-000000000001";
const SETTLE_MS = 20;

function navAt(path: string, role: MemberRole = "owner", gated = false): void {
  function Nav(): ReactElement {
    return (
      <>
        <p>page</p>
        <ConsoleNav studioSlug="demo" groups={navGroups({ role, gated, uploads: true })} />
      </>
    );
  }
  renderRoutes({ "/app": Nav, "/app/intakes": Nav, "/app/intakes/$intakeId": Nav }, path);
}

/** The studio has `count` new requests, and five older ones. */
function stubIntakes(count: number): SeenRequest[] {
  return stubApi({
    "GET /intakes": json(200, { items: [], counts: { new: count, replied: 5, booked: 0, archived: 0 } }),
  });
}

describe(ConsoleNav, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each<[number, () => string]>([
    [1, (): string => m.inbox_new_one()],
    [12, (): string => m.inbox_new_other({ count: "12" })],
  ])("says that %i requests are new, in a badge and in words", async (count, words) => {
    expect.assertions(2);

    stubIntakes(count);
    navAt("/app", "artist");
    const intakes = await screen.findByRole("link", { name: `${m.nav_intakes()} ${words()}` });

    expect(intakes.getAttribute("href")).toBe("/app/intakes");
    expect(intakes.querySelector('[data-slot="badge"]')?.textContent).toBe(String(count));
  });

  it.each([
    ["with nothing new", json(200, { items: [], counts: { new: 0, replied: 5, booked: 0, archived: 0 } })],
    ["when the count cannot be had", empty(500)],
  ])("shows Pedidos without a badge %s", async (_when, handler) => {
    expect.assertions(1);

    stubApi({ "GET /intakes": handler });
    navAt("/app");
    const intakes = await screen.findByRole("link", { name: m.nav_intakes() });
    await pause(SETTLE_MS);

    expect(intakes.textContent).toBe(m.nav_intakes());
  });

  it("counts a guest's own new requests, as the API gives them", async () => {
    expect.assertions(1);

    stubIntakes(3);
    navAt("/app", "guest");

    await expect(screen.findByText("3")).resolves.toBeDefined();
  });

  it("never asks for the requests as a guest outside their window", async () => {
    expect.assertions(1);

    const seen = stubIntakes(3);
    navAt("/app", "guest", true);
    await screen.findByText("page");
    await pause(SETTLE_MS);

    expect(seen).toStrictEqual([]);
  });

  it.each(["/app/intakes", "/app/intakes?status=replied", `/app/intakes/${INTAKE_ID}`])(
    "marks Pedidos, and only Pedidos, as the current page at %s",
    async (path) => {
      expect.assertions(2);

      stubIntakes(0);
      navAt(path);
      const intakes = await screen.findByRole("link", { name: m.nav_intakes() });

      expect(intakes.getAttribute("aria-current")).toBe("page");
      expect(screen.getByRole("link", { name: m.nav_home() }).getAttribute("aria-current")).toBeNull();
    },
  );
});
