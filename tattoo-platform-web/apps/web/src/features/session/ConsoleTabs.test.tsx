import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ConsoleTabs } from "./ConsoleTabs.tsx";
import { navGroups } from "./navItems.ts";

function tabsAt(path: string, role: MemberRole = "owner", gated = false): RenderedRoutes {
  const groups = navGroups({ role, gated, uploads: true });
  function Page(): ReactElement {
    return (
      <>
        <p>page</p>
        <ConsoleTabs studioSlug="demo" groups={groups} />
      </>
    );
  }
  return renderRoutes({ "/app": Page, "/app/vip": Page, "/app/clients": Page }, path);
}

function linksIn(element: HTMLElement): string[] {
  return within(element)
    .getAllByRole("link")
    .map((link) => link.textContent);
}

async function openMore(): Promise<HTMLElement> {
  fireEvent.click(await screen.findByRole("button", { name: m.nav_more() }));
  return screen.findByRole("dialog", { name: m.nav_more() });
}

describe(ConsoleTabs, () => {
  beforeEach(() => {
    stubApi({ "GET /intakes": json(200, { items: [], counts: { new: 2, replied: 0, booked: 0, archived: 0 } }) });
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("keeps the everyday screens at the foot, and the rest behind Mais", async () => {
    expect.assertions(2);

    tabsAt("/app");
    await screen.findByText(m.inbox_new_other({ count: "2" }));

    const bar = screen.getByRole("navigation", { name: m.shell_nav_label() });

    expect(linksIn(bar)).toStrictEqual([
      m.nav_home(),
      m.nav_agenda(),
      `${m.nav_intakes()}2 ${m.inbox_new_other({ count: "2" })}`,
      m.nav_clients(),
    ]);
    expect(linksIn(await openMore())).toStrictEqual([
      m.nav_vip(),
      m.nav_campaigns(),
      m.nav_insights(),
      m.nav_polls(),
      m.nav_portfolio(),
      m.nav_styles(),
      m.nav_guests(),
      m.nav_studio(),
    ]);
  });

  it("closes Mais once a screen is chosen", async () => {
    expect.assertions(2);

    const { pathname } = tabsAt("/app");
    const sheet = await openMore();
    fireEvent.click(within(sheet).getByRole("link", { name: m.nav_vip() }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(pathname()).toBe("/app/vip");
  });

  it("gives the focus back to Mais when it is closed without choosing", async () => {
    expect.hasAssertions();

    tabsAt("/app");
    const sheet = await openMore();
    fireEvent.click(within(sheet).getByRole("button", { name: m.shell_menu_close() }));
    await waitFor(() => {
      expect(document.activeElement?.textContent).toBe(m.nav_more());
    });
  });

  it("marks Mais as current while the page is one of those behind it", async () => {
    expect.assertions(2);

    tabsAt("/app/vip");
    const more = await screen.findByRole("button", { name: m.nav_more() });

    expect(more.getAttribute("aria-current")).toBe("true");

    cleanup();
    tabsAt("/app/clients");

    const elsewhere = await screen.findByRole("button", { name: m.nav_more() });

    expect(elsewhere.getAttribute("aria-current")).toBeNull();
  });

  it("gives a guest their screens and no Mais", async () => {
    expect.assertions(2);

    tabsAt("/app", "guest");
    const bar = await screen.findByRole("navigation", { name: m.shell_nav_label() });

    expect(linksIn(bar)).toStrictEqual([
      m.nav_home(),
      m.nav_agenda(),
      m.nav_intakes(),
      m.nav_portfolio(),
      m.nav_my_clients(),
    ]);
    expect(screen.queryByRole("button", { name: m.nav_more() })).toBeNull();
  });

  it("shows no bar to a guest outside their window", async () => {
    expect.assertions(1);

    tabsAt("/app", "guest", true);
    await screen.findByText("page");

    expect(screen.queryByRole("navigation")).toBeNull();
  });
});
