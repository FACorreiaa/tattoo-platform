// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { apiClient } from "@/lib/api.ts";
import { formatSpotDates } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { openMenu, renderConsole, resetConsole } from "@/testing/console.tsx";
import { empty, json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { queryClient } from "./queryClient.ts";
import { StudioSwitcher } from "./StudioSwitcher.tsx";

const DEMO_ID = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";
const OWN_ID = "11111111-2222-4333-8444-555555555555";
const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const OWN = { slug: "guest-studio", name: "Estúdio Convidado", defaultLocale: "pt-PT" };
const SPOT = {
  id: "20000000-0000-4000-8000-000000000001",
  startsOn: "2026-12-07",
  endsOn: "2026-12-14",
  status: "confirmed",
  access: "active",
  accessOpensAt: "2026-11-23T00:00:00Z",
  accessClosesAt: "2026-12-22T00:00:00Z",
  timeZone: "Europe/Lisbon",
};
const MEMBERSHIPS = [
  { tenant: DEMO, role: "guest", guestSpot: SPOT },
  { tenant: OWN, role: "owner" },
];
const AT_DEMO = {
  email: "guest@estudio.test",
  locale: null,
  activeTenant: DEMO,
  activeTenantId: DEMO_ID,
  memberships: MEMBERSHIPS,
  uploadsAvailable: true,
};
const AT_OWN = { ...AT_DEMO, activeTenant: OWN, activeTenantId: OWN_ID };

function Page(): ReactElement {
  return <p>console page</p>;
}

function Deeper(): ReactElement {
  return <p>deeper page</p>;
}

function trigger(name: string): HTMLElement {
  return screen.getByRole("button", { name: m.switcher_trigger({ studio: name }) });
}

describe(StudioSwitcher, () => {
  afterEach(resetConsole);

  it("is not there for a member of one studio", async () => {
    expect.assertions(1);

    stubApi({ "GET /me": json(200, { ...AT_DEMO, memberships: [{ tenant: OWN, role: "owner" }], activeTenant: OWN }) });
    renderConsole(Page);
    await screen.findByText("console page");

    expect(screen.queryByRole("button", { name: m.switcher_trigger({ studio: OWN.name }) })).toBeNull();
  });

  it("lists both studios with the role, and a guest's spot days, marking the active one", async () => {
    expect.assertions(4);

    stubApi({ "GET /me": json(200, AT_DEMO) });
    renderConsole(Page);
    await screen.findByText("console page");
    openMenu(trigger(DEMO.name));
    const items = await screen.findAllByRole("menuitemradio");

    expect(items.map((item) => item.getAttribute("aria-checked"))).toStrictEqual(["true", "false"]);
    expect(items[0]?.textContent).toContain(DEMO.name);
    expect(items[0]?.textContent).toContain(m.member_guest_spot({ dates: formatSpotDates(SPOT) }));
    expect(items[1]?.textContent).toContain(`${OWN.name}${m.member_role_owner()}`);
  });

  it("switches with PUT /me/active-tenant, reloads /me, and sends the new studio on the next write", async () => {
    expect.assertions(5);

    const headers: (string | null)[] = [];
    const seen = stubApi({
      "GET /me": onceThen(json(200, AT_DEMO), json(200, AT_OWN)),
      "PUT /me/active-tenant": empty(),
      "POST /auth/logout": (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return new Response(undefined, { status: 204 });
      },
    });
    renderConsole(Page);
    await screen.findByText("console page");
    openMenu(trigger(DEMO.name));
    fireEvent.click(await screen.findByRole("menuitemradio", { name: OWN.name }));

    await waitFor(() => {
      expect(trigger(OWN.name)).toBeDefined();
    });

    expect(seen.find(({ key }) => key === "PUT /me/active-tenant")?.body).toStrictEqual({ slug: OWN.slug });
    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
    // A switch made here is not news from another tab.
    expect(screen.queryByText(m.studio_changed())).toBeNull();

    await apiClient.POST("/auth/logout");

    expect(headers).toStrictEqual([OWN_ID]);
  });

  it("lands on /app after a switch: the page it was on belongs to the studio it left", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      "GET /me": onceThen(json(200, AT_DEMO), json(200, AT_OWN)),
      "PUT /me/active-tenant": empty(),
    });
    const pathname = renderConsole(Page, { more: { "/deeper": Deeper }, initial: "/app/deeper" });
    await screen.findByText("deeper page");
    openMenu(trigger(DEMO.name));
    fireEvent.click(await screen.findByRole("menuitemradio", { name: OWN.name }));

    await expect(screen.findByText("console page")).resolves.toBeDefined();

    expect(pathname()).toBe("/app");
    expect(trigger(OWN.name)).toBeDefined();
    expect(screen.queryByText(m.studio_changed())).toBeNull();
    expect(seen.filter(({ key }) => key === "GET /me")).toHaveLength(2);
  });

  it("stays on the page when another tab switched: only this tab's own switch moves it", async () => {
    expect.hasAssertions();

    stubApi({ "GET /me": onceThen(json(200, AT_DEMO), json(200, AT_OWN)) });
    const pathname = renderConsole(Page, { more: { "/deeper": Deeper }, initial: "/app/deeper" });
    await screen.findByText("deeper page");
    void queryClient.invalidateQueries({ queryKey: ["me"] });

    await expect(screen.findByText(m.studio_changed())).resolves.toBeDefined();

    expect(pathname()).toBe("/app/deeper");
  });

  it("clears the notice from another tab's switch when this tab switches itself", async () => {
    expect.hasAssertions();

    const otherTabThenBack = onceThen(json(200, AT_OWN), json(200, AT_DEMO));
    stubApi({
      "GET /me": onceThen(json(200, AT_DEMO), otherTabThenBack),
      "PUT /me/active-tenant": empty(),
    });
    renderConsole(Page);
    await screen.findByText("console page");
    // Another tab switched to the guest's own studio; a background /me brings it in.
    void queryClient.invalidateQueries({ queryKey: ["me"] });

    await expect(screen.findByText(m.studio_changed())).resolves.toBeDefined();

    openMenu(trigger(OWN.name));
    fireEvent.click(await screen.findByRole("menuitemradio", { name: DEMO.name }));

    await waitFor(() => {
      expect(trigger(DEMO.name)).toBeDefined();
    });

    expect(screen.queryByText(m.studio_changed())).toBeNull();
  });

  it("says so when the switch fails, and stays in the studio", async () => {
    expect.assertions(2);

    stubApi({
      "GET /me": json(200, AT_DEMO),
      "PUT /me/active-tenant": json(403, { code: "not_a_member", message: "x" }),
    });
    renderConsole(Page);
    await screen.findByText("console page");
    openMenu(trigger(DEMO.name));
    fireEvent.click(await screen.findByRole("menuitemradio", { name: OWN.name }));

    await expect(screen.findByText(m.switcher_failed())).resolves.toBeDefined();
    expect(trigger(DEMO.name)).toBeDefined();
  });
});
