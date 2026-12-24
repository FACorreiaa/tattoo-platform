import { cleanup, screen } from "@testing-library/react";
import type { components } from "@tp/api-client";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { ScoreBreakdown } from "./ScoreBreakdown.tsx";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const SCORE = `GET /clients/${ANA_ID}/score`;
const NOW = new Date("2026-12-13T12:00:00Z");
const DAY_MS = 86_400_000;
const DAYS_AGO = 100;

// 2 × 40 + 35 + 1 × 10 + 1 × 15 + 0 × 25 + 3 × 2 = 146; × 0.75 = 109.5, rounded to 110.
const FIXTURE: components["schemas"]["ClientScore"] = {
  components: {
    sessions: 2,
    spendPoints: 35,
    bookingsKept: 1,
    shopPurchases: 1,
    referralsConverted: 0,
    replies: 3,
    raw: 146,
    recency: 0.75,
    lastActivity: new Date(NOW.getTime() - DAYS_AGO * DAY_MS).toISOString(),
    score: 110,
  },
  tier: { rank: 1, name: "Bronze" },
  computedAt: "2026-12-13T11:59:00Z",
};

function show(body: unknown): void {
  stubApi({ [SCORE]: json(200, body) });
  function Page(): ReactElement {
    return <ScoreBreakdown studioSlug="demo" clientId={ANA_ID} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
}

describe(ScoreBreakdown, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
  });

  afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("prints each component that gave points as its formula, the recency in words and the total", async () => {
    expect.assertions(3);

    show(FIXTURE);
    const ago = new Intl.RelativeTimeFormat("pt-PT", { numeric: "auto" }).format(-3, "month");
    await screen.findByText("40 × 2 sessões = 80");

    expect(screen.getAllByRole("listitem").map((line) => line.textContent)).toStrictEqual([
      "40 × 2 sessões = 80",
      m.score_spend({ points: "35" }),
      "10 × 1 marcação cumprida = 10",
      "15 × 1 compra na loja = 15",
      "2 × 3 respostas = 6",
    ]);
    expect(screen.getByText(`Última atividade ${ago} → ×0,75`)).toBeDefined();
    expect(
      [m.score_raw({ points: "146" }), m.score_total({ score: "110" })].map(
        (text) => screen.getByText(text).textContent,
      ),
    ).toStrictEqual([m.score_raw({ points: "146" }), m.score_total({ score: "110" })]);
  });

  it("says when there has been no activity in the window", async () => {
    expect.assertions(3);

    show({
      ...FIXTURE,
      components: {
        ...FIXTURE.components,
        sessions: 0,
        spendPoints: 0,
        bookingsKept: 0,
        shopPurchases: 0,
        referralsConverted: 0,
        replies: 0,
        raw: 0,
        recency: 0,
        score: 0,
        // oxlint-disable-next-line unicorn/no-null -- the API's own "never"
        lastActivity: null,
      },
    });

    await expect(screen.findByText(m.score_no_activity())).resolves.toBeDefined();
    // Nothing gave points, so there are no formulas, and the line above already names the 24 months.
    expect(screen.queryAllByRole("listitem")).toHaveLength(0);
    expect(screen.queryByText(m.score_window())).toBeNull();
  });

  it("says a client not scored yet has no score", async () => {
    expect.assertions(1);

    // oxlint-disable-next-line unicorn/no-null -- as above
    show({ ...FIXTURE, tier: null, computedAt: null });

    await expect(screen.findByText(m.score_not_yet())).resolves.toBeDefined();
  });
});
