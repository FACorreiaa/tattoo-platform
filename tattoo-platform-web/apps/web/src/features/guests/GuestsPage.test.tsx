// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { useMemo } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { GuestsPage } from "./GuestsPage.tsx";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const SETTINGS = { guestAccessDaysBefore: 14, guestAccessDaysAfter: 7, timeZone: "Europe/Lisbon" };

function sessionAs(role: MemberRole): ActiveSession {
  return {
    me: {
      email: "a@b.test",
      locale: null,
      activeTenant: DEMO,
      activeTenantId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
      memberships: [{ tenant: DEMO, role }],
      uploadsAvailable: true,
    },
    studio: DEMO,
  };
}

type Routes = Parameters<typeof stubApi>[0];

const OWNER_ROUTES: Routes = {
  "GET /guest-spots": json(200, { items: [], total: 0 }),
  "GET /studio/settings": json(200, SETTINGS),
  "PATCH /studio/settings": json(200, SETTINGS),
};

function show(role: MemberRole, routes: Routes = OWNER_ROUTES): ReturnType<typeof stubApi> {
  const seen = stubApi(routes);
  function Page(): ReactElement {
    const session = useMemo(() => sessionAs(role), []);
    return (
      <ActiveSessionContext value={session}>
        <GuestsPage />
      </ActiveSessionContext>
    );
  }
  renderRoutes({ "/app/guests": Page }, "/app/guests");
  return seen;
}

describe(GuestsPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("gives the owner the spots, the invitation form and the access window", async () => {
    expect.assertions(3);

    show("owner");

    await expect(screen.findByRole("heading", { level: 1, name: m.guests_title() })).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 2, name: m.invite_title() })).toBeDefined();
    expect(screen.getByRole("heading", { level: 2, name: m.window_title() })).toBeDefined();
  });

  it("leaves reads refused with studio_changed to the console's notice: no message of its own", async () => {
    expect.hasAssertions();

    const changed = json(409, { code: "studio_changed", message: "x" });
    const seen = show("owner", { "GET /guest-spots": changed, "GET /studio/settings": changed });
    await waitFor(() => {
      expect(seen.filter(({ key }) => key.startsWith("GET"))).toHaveLength(2);
    });
    // Let the refused reads settle into the page.
    await pause(50);

    expect(screen.queryByText(m.guests_failed())).toBeNull();
    expect(screen.queryByText(m.window_load_failed())).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("reloads the spots after the access window is saved, since their groups depend on it", async () => {
    // waitFor retries its assertion, so the count is not fixed.
    expect.hasAssertions();

    const seen = show("owner");
    fireEvent.click(await screen.findByRole("button", { name: m.window_save() }));

    await waitFor(() => {
      expect(seen.filter(({ key }) => key === "GET /guest-spots")).toHaveLength(2);
    });
  });

  it.each<MemberRole>(["artist", "assistant", "guest"])(
    "tells a %s who comes here directly that the page is the owner's, and asks the API nothing",
    async (role) => {
      expect.assertions(2);

      const seen = show(role);

      await expect(
        screen.findByRole("heading", { level: 1, name: m.guests_owner_only_title() }),
      ).resolves.toBeDefined();
      expect(seen).toHaveLength(0);
    },
  );
});
