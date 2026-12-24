import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY, setLocale } from "@/features/i18n/locale.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import type { PublicPost, PublicStudio, StudioPageLookup } from "./loadStudio.ts";
import { StudioRoute } from "./StudioRoute.tsx";

// The gallery's chunk does not arrive: a dropped connection, or a deploy that took the file away.

vi.mock(import("./Gallery.tsx"), () => {
  throw new Error("no such chunk");
});

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "Linha fina.", links: [] },
  guestSpots: [],
};
const ROSE: PublicPost = {
  id: "p1",
  title: "Rosa",
  caption: "",
  publishedAt: "2026-12-01T10:00:00Z",
  images: [
    {
      width: 600,
      height: 800,
      alt: "Rosa no antebraço",
      sources: [{ box: 400, width: 300, height: 400, url: "/api/public/media/demo/p1/400.jpg" }],
    },
  ],
  styles: [],
  cover: 0,
};
const SERVICE = {
  id: "s1",
  name: "Fine line",
  description: "",
  priceCents: 15_000,
  priceFrom: true,
  durationMinutes: 120,
  depositCents: 0,
  bookableOnline: false,
};
const LOOKUP: StudioPageLookup = {
  found: true,
  studio: STUDIO,
  posts: { items: [ROSE], applied: [], sort: "recent" },
};
/** Long enough for a chunk that was asked for to have failed, and for React, which may hold an error back, to show it. */
const SETTLE_MS = 800;
const OK = 200;

function Studio(): ReturnType<typeof StudioRoute> {
  return <StudioRoute lookup={LOOKUP} />;
}

describe("a studio's page whose gallery does not load", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    setLocale("pt-PT");
    stubApi({
      "GET /public/studios/demo/booking": json(OK, {
        open: false,
        timeZone: "Europe/Lisbon",
        services: [SERVICE],
        artists: [],
      }),
    });
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("keeps all the rest, says in its place that the work is missing, and links to the page again", async () => {
    expect.assertions(5);

    globalThis.history.replaceState(undefined, "", "/demo?tags=t1#top");
    renderRoutes({ "/demo": Studio }, "/demo?tags=t1");
    await pause(SETTLE_MS);

    expect(screen.queryByRole("heading", { level: 1, name: STUDIO.name })).not.toBeNull();
    expect(screen.queryByText("Linha fina.")).not.toBeNull();
    expect(screen.queryByText("Fine line")).not.toBeNull();
    expect(screen.queryByRole("alert")?.textContent).toBe("Não foi possível carregar os trabalhos.");
    // Another load of the page, not a jump in it, and with the filter it may have.
    expect(screen.getByRole("link", { name: "Recarregar a página" }).getAttribute("href")).toBe("/demo?tags=t1");
  });
});
