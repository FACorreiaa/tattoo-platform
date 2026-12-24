// `locale` is `null` in the API's own answers.
/* oxlint-disable unicorn/no-null */
import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { useMemo } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { ActiveSessionContext } from "@/features/session/activeSession.ts";
import type { ActiveSession } from "@/features/session/RequireSession.tsx";
import type { MemberRole } from "@/lib/members.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { TiersPage } from "./TiersPage.tsx";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const STAFF_ROUTES: Routes = {
  "GET /vip/tiers": json(200, { items: [], total: 0 }),
};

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

function show(role: MemberRole): ReturnType<typeof stubApi> {
  const seen = stubApi(STAFF_ROUTES);
  function Page(): ReactElement {
    const session = useMemo(() => sessionAs(role), []);
    return (
      <ActiveSessionContext value={session}>
        <TiersPage />
      </ActiveSessionContext>
    );
  }
  renderRoutes({ "/app/vip/tiers": Page }, "/app/vip/tiers");
  return seen;
}

describe(TiersPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("gives the owner the tier editor and the way back to the ranking", async () => {
    expect.assertions(3);

    show("owner");

    await expect(screen.findByRole("button", { name: m.tiers_save() })).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 1, name: m.tiers_title() })).toBeDefined();
    expect(screen.getByRole("link", { name: m.tiers_back() }).getAttribute("href")).toBe("/app/vip");
  });

  it.each(["artist", "assistant"] as const)(
    "tells an %s the tiers are the owner's, and asks the API nothing",
    async (role) => {
      expect.assertions(3);

      const seen = show(role);

      await expect(screen.findByText(m.tiers_read_only())).resolves.toBeDefined();
      expect(screen.queryByRole("button", { name: m.tiers_save() })).toBeNull();
      expect(seen).toHaveLength(0);
    },
  );

  it("tells a guest the page is not theirs, and asks the API nothing", async () => {
    expect.assertions(3);

    const seen = show("guest");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(screen.queryByRole("link", { name: m.tiers_back() })).toBeNull();
    expect(seen).toHaveLength(0);
  });
});
