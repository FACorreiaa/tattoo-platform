import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { openForm, setUp, tearDown } from "@/features/booking/bookingHarness.ts";
import { visit as visitIntake } from "@/features/intake/intakeHarness.ts";
import type { PostPageLookup, PublicPost, PublicStudio, StudioPageLookup } from "@/features/studio/loadStudio.ts";
import { PostRoute } from "@/features/studio/PostRoute.tsx";
import { StudioRoute } from "@/features/studio/StudioRoute.tsx";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { pause, stubApi } from "@/testing/stubApi.ts";

// The footer's chunk does not arrive: a dropped connection, or a deploy that took the file away.

vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon: vi.fn<() => void>() }));
vi.mock(import("./VisitorFooter.tsx"), () => {
  throw new Error("no such chunk");
});

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
};
const POST: PublicPost = {
  id: "p1",
  title: "Rosa fina",
  caption: "",
  publishedAt: "2026-12-01T10:00:00Z",
  images: [],
  styles: [],
  cover: 0,
};
const STUDIO_PAGE: StudioPageLookup = {
  found: true,
  studio: STUDIO,
  posts: { items: [], applied: [], sort: "recent" },
};
const POST_PAGE: PostPageLookup = { found: true, studio: STUDIO, post: POST };
/** Long enough for a chunk that was asked for to have failed, and for React, which may hold an error back, to show it. */
const SETTLE_MS = 800;

function Studio(): ReturnType<typeof StudioRoute> {
  return <StudioRoute lookup={STUDIO_PAGE} />;
}

function Post(): ReturnType<typeof PostRoute> {
  return <PostRoute lookup={POST_PAGE} />;
}

describe("a page whose visitor footer does not load", () => {
  beforeEach(() => {
    setUp();
    stubApi({});
  });

  afterEach(tearDown);

  it.each([
    [
      "the studio's page",
      () => {
        renderRoutes({ "/demo": Studio }, "/demo");
      },
      () => STUDIO.name,
    ],
    [
      "a post",
      () => {
        renderRoutes({ "/demo": Post }, "/demo");
      },
      () => "Rosa fina",
    ],
    [
      "the request form",
      () => {
        visitIntake();
      },
      () => m.intake_step_idea(),
    ],
    ["the booking form", openForm, () => m.book_title({ service: "Fine line" })],
  ])("still shows %s, with the footer's pickers", async (_what, open, title) => {
    expect.assertions(2);

    await open();
    await pause(SETTLE_MS);

    expect(screen.queryByRole("heading", { level: 1 })?.textContent).toContain(title());
    expect(screen.queryByRole("contentinfo")?.textContent).toContain(m.locale_switcher_label());
  });
});
