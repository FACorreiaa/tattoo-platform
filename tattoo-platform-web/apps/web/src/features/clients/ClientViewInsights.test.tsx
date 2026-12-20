// `tier` is `null` in the API's own answers for a client with none.
/* oxlint-disable unicorn/no-null */
import { cleanup, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { NO_CONSENTS } from "@/features/consent/consentFixtures.ts";
import { NO_INSIGHTS } from "@/features/insights/insightsFixtures.ts";
import { NO_EVENTS, UNSCORED } from "@/features/vip/scoreFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import { ClientDetail } from "./ClientDetail.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
type Role = Parameters<typeof ClientDetail>[0]["role"];

const ANA = {
  id: ANA_ID,
  name: "Ana Sousa",
  email: "ana@example.test",
  phone: "+351912345678",
  locale: "pt-PT",
  source: "walk_in",
  createdAt: "2026-12-01T10:00:00Z",
  tier: null,
  artists: [],
};
const INSIGHTS = `GET /clients/${ANA_ID}/insights`;

function show(role: Role): ReturnType<typeof stubApi> {
  const seen = stubApi({
    [`GET /clients/${ANA_ID}`]: json(200, ANA),
    "GET /studio/members": json(200, { items: [] }),
    [`GET /clients/${ANA_ID}/events`]: json(200, NO_EVENTS),
    [`GET /clients/${ANA_ID}/score`]: json(200, UNSCORED),
    [`GET /clients/${ANA_ID}/consents`]: json(200, NO_CONSENTS),
    [INSIGHTS]: json(200, NO_INSIGHTS),
  });
  function Page(): ReactElement {
    return <ClientDetail studioSlug="demo" clientId={ANA_ID} role={role} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

describe("the client page's interest and personal link", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each<Role>(["owner", "artist", "assistant"])("gives an %s both, from the client's insights", async (role) => {
    expect.hasAssertions();

    const seen = show(role);

    await expect(screen.findByRole("heading", { level: 2, name: m.client_insights_title() })).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.client_link_copy() })).toBeDefined();
    expect(screen.getByRole("button", { name: m.client_link_revoke() })).toBeDefined();

    await waitFor(() => {
      expect(seen.filter(({ key }) => key === INSIGHTS)).toHaveLength(1);
    });
  });

  it("gives a guest neither, and asks the API for no insights", async () => {
    expect.assertions(4);

    const seen = show("guest");
    await screen.findByRole("heading", { level: 2, name: m.client_artists_title() });
    await pause(50);

    expect(screen.queryByRole("heading", { level: 2, name: m.client_insights_title() })).toBeNull();
    expect(screen.queryByRole("button", { name: m.client_link_copy() })).toBeNull();
    expect(screen.queryByRole("button", { name: m.client_link_revoke() })).toBeNull();
    expect(seen.filter(({ key }) => key === INSIGHTS)).toHaveLength(0);
  });
});
