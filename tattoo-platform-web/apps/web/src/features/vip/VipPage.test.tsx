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

import { VipPage } from "./VipPage.tsx";

const DEMO = { slug: "demo", name: "Estúdio Tinta Demo", defaultLocale: "pt-PT" };
const STAFF_ROUTES: Routes = {
  "GET /vip/ranking": json(200, { items: [], total: 0 }),
  "GET /vip/distribution": json(200, { tiers: [], untiered: 0 }),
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
        <VipPage />
      </ActiveSessionContext>
    );
  }
  renderRoutes({ "/app/vip": Page }, "/app/vip");
  return seen;
}

describe(VipPage, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("tells a guest the page is not theirs, and asks the API nothing", async () => {
    expect.assertions(2);

    const seen = show("guest");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(seen).toHaveLength(0);
  });

  it("shows the owner the ranking, the distribution and the tier editor", async () => {
    expect.assertions(3);

    show("owner");

    await expect(screen.findByRole("button", { name: m.tiers_save() })).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 2, name: m.vip_ranking_title() })).toBeDefined();
    expect(screen.getByRole("heading", { level: 2, name: m.distribution_title() })).toBeDefined();
  });

  it("gives an artist the ranking but not the tier editor", async () => {
    expect.assertions(2);

    const seen = show("artist");

    await expect(screen.findByText(m.vip_ranking_empty_active())).resolves.toBeDefined();
    expect(seen.filter(({ key }) => key === "GET /vip/tiers")).toHaveLength(0);
  });
});
