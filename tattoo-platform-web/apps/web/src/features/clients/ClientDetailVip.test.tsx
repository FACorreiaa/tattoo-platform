// `tier` is `null` in the API's own answers for a client with none.
/* oxlint-disable unicorn/no-null */
import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { NO_CONSENTS } from "@/features/consent/consentFixtures.ts";
import { NO_EVENTS, UNSCORED } from "@/features/vip/scoreFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ClientDetail } from "./ClientDetail.tsx";
import type { ClientDetail as Detail, MemberRole } from "./clientQueries.ts";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const ANA: Detail = { id: ANA_ID, name: "Ana Sousa", createdAt: "2026-12-01T10:00:00Z", tier: null, artists: [] };
const DETAIL = `GET /clients/${ANA_ID}`;
const SCORE = `GET /clients/${ANA_ID}/score`;

function show(routes: Routes, role: MemberRole): ReturnType<typeof stubApi> {
  const seen = stubApi({
    "GET /studio/members": json(200, { items: [] }),
    [`GET /clients/${ANA_ID}/events`]: json(200, NO_EVENTS),
    [SCORE]: json(200, UNSCORED),
    [`GET /clients/${ANA_ID}/consents`]: json(200, NO_CONSENTS),
    [`GET /clients/${ANA_ID}/insights`]: json(200, {
      score: 0,
      status: "never",
      consent: "unasked",
      styles: [],
      recent: [],
    }),
    ...routes,
  });
  function Page(): ReactElement {
    return <ClientDetail studioSlug="demo" clientId={ANA_ID} role={role} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

describe(ClientDetail, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows the tier badge next to the name, on its token", async () => {
    expect.assertions(1);

    show({ [DETAIL]: json(200, { ...ANA, tier: { rank: 3, name: "Gold" } }) }, "owner");
    await screen.findByRole("heading", { level: 1, name: "Ana Sousa" });

    expect(screen.getByText("Gold").classList.contains("bg-tier-gold")).toBe(true);
  });

  it("shows staff the score and the activity", async () => {
    expect.assertions(2);

    show({ [DETAIL]: json(200, ANA) }, "artist");

    await expect(screen.findByText(m.score_not_yet())).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 2, name: m.activity_title() })).toBeDefined();
  });

  it("shows a guest the activity and the record form, and never asks for the score", async () => {
    expect.assertions(4);

    const seen = show({ [DETAIL]: json(200, ANA) }, "guest");

    await expect(screen.findByText(m.activity_empty())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.record_submit() })).toBeDefined();
    expect(screen.queryByRole("heading", { level: 2, name: m.score_title() })).toBeNull();
    expect(seen.filter(({ key }) => key === SCORE)).toHaveLength(0);
  });
});
