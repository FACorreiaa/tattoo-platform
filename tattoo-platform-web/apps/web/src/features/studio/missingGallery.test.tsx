import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY, setLocale } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, pause, stubApi } from "@/testing/stubApi.ts";

import type { PublicPost, PublicStudio, StudioPageLookup } from "./loadStudio.ts";
import { StudioRoute } from "./StudioRoute.tsx";

// The gallery's chunk does not arrive: a dropped connection, or a deploy that took the file away.

const network = vi.hoisted(() => ({ isDown: true }));
vi.mock(import("./Gallery.tsx"), (importOriginal) => {
  if (network.isDown) {
    throw new Error("no such chunk");
  }
  return importOriginal();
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

async function open(): Promise<void> {
  renderRoutes({ "/demo": Studio }, "/demo");
  await pause(SETTLE_MS);
}

async function retry(): Promise<void> {
  fireEvent.click(screen.getByRole("button", { name: m.common_retry() }));
  await pause(SETTLE_MS);
}

describe("a studio's page whose gallery does not load", () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
    setLocale("pt-PT");
    network.isDown = true;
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

  it("keeps all the rest, and says in its place that the work is missing", async () => {
    expect.assertions(4);

    await open();

    expect(screen.queryByRole("heading", { level: 1, name: STUDIO.name })).not.toBeNull();
    expect(screen.queryByText("Linha fina.")).not.toBeNull();
    expect(screen.queryByText("Fine line")).not.toBeNull();
    expect(screen.queryByRole("alert")?.textContent).toBe(
      "Não foi possível carregar os trabalhos. Tenta outra vez, ou recarrega a página.",
    );
  });

  it("asks for it again, and moves the focus from the button to the work that took its place", async () => {
    expect.assertions(4);

    await open();
    await retry();

    expect(screen.queryByRole("alert")).not.toBeNull();

    network.isDown = false;
    await retry();

    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("link", { name: "Rosa no antebraço" })).not.toBeNull();
    expect(document.activeElement?.contains(screen.getByRole("link", { name: "Rosa no antebraço" }))).toBe(true);
  });
});
