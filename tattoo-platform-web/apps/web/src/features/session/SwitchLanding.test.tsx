import { Link } from "@tanstack/react-router";
// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { openMenu, renderConsole, resetConsole } from "@/testing/console.tsx";
import { empty, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const OWN = { slug: "guest-studio", name: "Estúdio Convidado", defaultLocale: "pt-PT" };
const MEMBERSHIPS = [
  { tenant: DEMO, role: "owner" },
  { tenant: OWN, role: "owner" },
];
const AT_DEMO = {
  email: "a@b.test",
  locale: null,
  activeTenant: DEMO,
  activeTenantId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
  memberships: MEMBERSHIPS,
  uploadsAvailable: true,
};
const AT_OWN = { ...AT_DEMO, activeTenant: OWN, activeTenantId: "11111111-2222-4333-8444-555555555555" };

/** The console's index with a way to another page, as a person would go after landing. */
function PageWithLink(): ReactElement {
  return <Link to="/app/guests">console page</Link>;
}

function Other(): ReactElement {
  return <p>other page</p>;
}

function trigger(name: string): HTMLElement {
  return screen.getByRole("button", { name: m.switcher_trigger({ studio: name }) });
}

describe("landing after this tab's own switch", () => {
  afterEach(resetConsole);

  it("happens once: a page the person opens afterwards stays open", async () => {
    expect.hasAssertions();

    stubApi({ "GET /me": onceThen(json(200, AT_DEMO), json(200, AT_OWN)), "PUT /me/active-tenant": empty() });
    const pathname = renderConsole(PageWithLink, { more: { "/guests": Other } });
    await screen.findByText("console page");
    openMenu(trigger(DEMO.name));
    fireEvent.click(await screen.findByRole("menuitemradio", { name: OWN.name }));
    await waitFor(() => {
      expect(trigger(OWN.name)).toBeDefined();
    });
    fireEvent.click(screen.getByRole("link", { name: "console page" }));
    await screen.findByText("other page");
    // Long enough for a second landing to show.
    await pause(100);

    expect(pathname()).toBe("/app/guests");
  });
});
