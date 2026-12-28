import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ConsoleNav } from "./ConsoleNav.tsx";
import { navGroups } from "./navItems.ts";

const CLIENT_ID = "00000000-0000-4000-8000-000000000001";

/** Mounts the nav at every console path, as the role and gate given, and with or without uploads. */
function navAt(
  path: string,
  role: MemberRole | undefined = "owner",
  { gated = false, uploads = true }: { gated?: boolean; uploads?: boolean } = {},
): void {
  function Nav(): ReactElement {
    return (
      <>
        <p>page</p>
        <ConsoleNav studioSlug="demo" groups={navGroups({ role, gated, uploads })} />
      </>
    );
  }
  renderRoutes(
    {
      "/app": Nav,
      "/app/agenda": Nav,
      "/app/agenda/settings": Nav,
      "/app/services": Nav,
      "/app/clients": Nav,
      "/app/clients/new": Nav,
      "/app/clients/$clientId": Nav,
      "/app/guests": Nav,
      "/app/vip": Nav,
      "/app/campaigns": Nav,
      "/app/campaigns/new": Nav,
      "/app/campaigns/$campaignId/queue": Nav,
      "/app/portfolio": Nav,
      "/app/portfolio/new": Nav,
      "/app/portfolio/$postId": Nav,
      "/app/studio": Nav,
    },
    path,
  );
}

function linkNames(): string[] {
  return screen.queryAllByRole("link").map((link) => link.textContent);
}

describe(ConsoleNav, () => {
  beforeEach(() => {
    stubApi({ "GET /intakes": json(200, { items: [], counts: { new: 0, replied: 0, booked: 0, archived: 0 } }) });
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each<[MemberRole, boolean, () => string[]]>([
    [
      "owner",
      false,
      () => [
        m.nav_home(),
        m.nav_agenda(),
        m.nav_intakes(),
        m.nav_clients(),
        m.nav_vip(),
        m.nav_campaigns(),
        m.nav_insights(),
        m.nav_polls(),
        m.nav_portfolio(),
        m.nav_styles(),
        m.nav_guests(),
        m.nav_studio(),
      ],
    ],
    [
      "artist",
      false,
      () => [
        m.nav_home(),
        m.nav_agenda(),
        m.nav_intakes(),
        m.nav_clients(),
        m.nav_vip(),
        m.nav_campaigns(),
        m.nav_insights(),
        m.nav_polls(),
        m.nav_portfolio(),
        m.nav_styles(),
      ],
    ],
    [
      "assistant",
      false,
      () => [
        m.nav_home(),
        m.nav_agenda(),
        m.nav_intakes(),
        m.nav_clients(),
        m.nav_vip(),
        m.nav_campaigns(),
        m.nav_insights(),
        m.nav_polls(),
        m.nav_portfolio(),
        m.nav_styles(),
      ],
    ],
    ["guest", false, () => [m.nav_home(), m.nav_agenda(), m.nav_intakes(), m.nav_portfolio(), m.nav_my_clients()]],
    ["guest", true, () => []],
  ])("shows a %s (gated: %s) only their items", async (role, gated, expected) => {
    expect.assertions(1);

    navAt("/app", role, { gated });
    await screen.findByText("page");

    expect(linkNames()).toStrictEqual(expected());
  });

  it.each<[MemberRole, () => string[]]>([
    [
      "owner",
      () => [
        m.nav_home(),
        m.nav_agenda(),
        m.nav_intakes(),
        m.nav_clients(),
        m.nav_vip(),
        m.nav_campaigns(),
        m.nav_insights(),
        m.nav_polls(),
        m.nav_styles(),
        m.nav_guests(),
        m.nav_studio(),
      ],
    ],
    [
      "artist",
      () => [
        m.nav_home(),
        m.nav_agenda(),
        m.nav_intakes(),
        m.nav_clients(),
        m.nav_vip(),
        m.nav_campaigns(),
        m.nav_insights(),
        m.nav_polls(),
        m.nav_styles(),
      ],
    ],
    ["guest", () => [m.nav_home(), m.nav_agenda(), m.nav_intakes(), m.nav_my_clients()]],
  ])("gives a %s no Portfólio while the server cannot take uploads (ruling T26)", async (role, expected) => {
    expect.assertions(1);

    navAt("/app", role, { uploads: false });
    await screen.findByText("page");

    expect(linkNames()).toStrictEqual(expected());
  });

  it("names the two groups after the everyday one, and gives a guest one plain list", async () => {
    expect.assertions(2);

    navAt("/app");
    await screen.findByText("page");

    expect(screen.getAllByRole("list").map((list) => list.getAttribute("aria-labelledby") !== null)).toStrictEqual([
      false,
      true,
      true,
    ]);

    cleanup();
    navAt("/app", "guest");
    await screen.findByText("page");

    expect(screen.getAllByRole("list")).toHaveLength(1);
  });

  it.each(["/app", "/app?q=ana"])("marks Início, and only Início, as the current page at %s", async (path) => {
    expect.assertions(3);

    navAt(path);
    const home = await screen.findByRole("link", { name: m.nav_home() });

    expect(home.getAttribute("aria-current")).toBe("page");
    expect(home.getAttribute("href")).toBe("/app");
    expect(screen.getByRole("link", { name: m.nav_clients() }).getAttribute("aria-current")).toBeNull();
  });

  it.each(["/app/clients", "/app/clients?q=ana", "/app/clients/new", `/app/clients/${CLIENT_ID}`])(
    "marks Clientes, and only Clientes, as the current page at %s",
    async (path) => {
      expect.assertions(4);

      navAt(path);
      const clients = await screen.findByRole("link", { name: m.nav_clients() });

      expect(clients.getAttribute("aria-current")).toBe("page");
      expect(clients.getAttribute("href")).toBe("/app/clients");
      expect(screen.getByRole("link", { name: m.nav_home() }).getAttribute("aria-current")).toBeNull();
      expect(screen.getByRole("link", { name: m.nav_guests() }).getAttribute("aria-current")).toBeNull();
    },
  );

  it.each(["/app/portfolio", "/app/portfolio/new", `/app/portfolio/${CLIENT_ID}`])(
    "marks Portfólio, and only Portfólio, as the current page at %s",
    async (path) => {
      expect.assertions(3);

      navAt(path, "guest");
      const portfolio = await screen.findByRole("link", { name: m.nav_portfolio() });

      expect(portfolio.getAttribute("aria-current")).toBe("page");
      expect(portfolio.getAttribute("href")).toBe("/app/portfolio");
      expect(screen.getByRole("link", { name: m.nav_home() }).getAttribute("aria-current")).toBeNull();
    },
  );

  it.each(["/app/agenda", "/app/agenda?week=2027-01-04", "/app/agenda/settings", "/app/services"])(
    "marks Agenda, and only Agenda, as the current page at %s",
    async (path) => {
      expect.assertions(3);

      navAt(path, "assistant");
      const agenda = await screen.findByRole("link", { name: m.nav_agenda() });

      expect(agenda.getAttribute("aria-current")).toBe("page");
      expect(agenda.getAttribute("href")).toBe("/app/agenda");
      expect(screen.getByRole("link", { name: m.nav_home() }).getAttribute("aria-current")).toBeNull();
    },
  );

  it("marks Estúdio as the current page at /app/studio, for the owner only", async () => {
    expect.assertions(2);

    navAt("/app/studio");
    const studio = await screen.findByRole("link", { name: m.nav_studio() });

    expect(studio.getAttribute("aria-current")).toBe("page");
    expect(studio.getAttribute("href")).toBe("/app/studio");
  });

  it("marks Guests, and only Guests, as the current page at /app/guests", async () => {
    expect.assertions(2);

    navAt("/app/guests");
    const guests = await screen.findByRole("link", { name: m.nav_guests() });

    expect(guests.getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: m.nav_clients() }).getAttribute("aria-current")).toBeNull();
  });

  it("marks VIP, and only VIP, as the current page at /app/vip", async () => {
    expect.assertions(3);

    navAt("/app/vip", "artist");
    const vip = await screen.findByRole("link", { name: m.nav_vip() });

    expect(vip.getAttribute("aria-current")).toBe("page");
    expect(vip.getAttribute("href")).toBe("/app/vip");
    expect(screen.getByRole("link", { name: m.nav_clients() }).getAttribute("aria-current")).toBeNull();
  });

  it.each(["/app/campaigns", "/app/campaigns/new", "/app/campaigns/30000000-0000-4000-8000-000000000001/queue"])(
    "marks Campanhas, and only Campanhas, as the current page at %s",
    async (path) => {
      expect.assertions(3);

      navAt(path, "artist");
      const campaigns = await screen.findByRole("link", { name: m.nav_campaigns() });

      expect(campaigns.getAttribute("aria-current")).toBe("page");
      expect(campaigns.getAttribute("href")).toBe("/app/campaigns");
      expect(screen.getByRole("link", { name: m.nav_clients() }).getAttribute("aria-current")).toBeNull();
    },
  );

  it("marks a guest's own clients as current on a client page", async () => {
    expect.assertions(1);

    navAt(`/app/clients/${CLIENT_ID}`, "guest");
    const mine = await screen.findByRole("link", { name: m.nav_my_clients() });

    expect(mine.getAttribute("aria-current")).toBe("page");
  });
});
