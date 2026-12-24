import { screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { PublicStudio, StudioPageLookup } from "@/features/studio/loadStudio.ts";
import { StudioRoute } from "@/features/studio/StudioRoute.tsx";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { pause, stubApi } from "@/testing/stubApi.ts";

import { appointment, MANAGE, press, setUp, tearDown, title } from "./bookingHarness.ts";
import { ManageHarness } from "./HarnessPages.tsx";

// A part of a page that comes in its own chunk, which does not arrive: a dropped connection, or a deploy that took
// the file away.

const network = vi.hoisted(() => ({ isDown: true }));
vi.mock(import("./Offer.tsx"), () => {
  throw new Error("no such chunk");
});
vi.mock(import("./CancelBooking.tsx"), (importOriginal) => {
  if (network.isDown) {
    throw new Error("no such chunk");
  }
  return importOriginal();
});

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
};
const LOOKUP: StudioPageLookup = { found: true, studio: STUDIO, posts: { items: [], applied: [], sort: "recent" } };
/** Long enough for a chunk that was asked for to have come, or failed. */
const SETTLE_MS = 800;

function Studio(): ReturnType<typeof StudioRoute> {
  return <StudioRoute lookup={LOOKUP} />;
}

async function openManage(): Promise<void> {
  stubApi({ [MANAGE]: appointment() });
  renderRoutes({ "/demo/manage": ManageHarness }, "/demo/manage");
  await pause(SETTLE_MS);
}

describe("a page without one of its parts", () => {
  beforeEach(() => {
    setUp();
    network.isDown = true;
  });

  afterEach(tearDown);

  it("is still the studio's when the services do not load", async () => {
    expect.assertions(1);

    stubApi({});
    renderRoutes({ "/demo": Studio }, "/demo");
    await pause(SETTLE_MS);

    expect(screen.queryByRole("heading", { level: 1, name: STUDIO.name })).not.toBeNull();
  });

  it("still says how the session stands when the way to cancel does not load, and why it is missing", async () => {
    expect.assertions(3);

    await openManage();

    expect(title()).toBe(m.manage_requested_title());
    expect(screen.queryByText("Leonor Vaz")).not.toBeNull();
    expect(screen.queryByRole("alert")?.textContent).toBe(
      "Não foi possível carregar o botão de cancelar. Tenta outra vez, ou recarrega a página.",
    );
  });

  it("asks for the way to cancel again, and says so when it still does not come", async () => {
    expect.assertions(4);

    await openManage();
    screen.getByRole("button", { name: m.common_retry() }).focus();
    await press(m.common_retry());
    await pause(SETTLE_MS);

    expect(screen.queryByRole("alert")).not.toBeNull();
    expect(document.activeElement?.textContent).toBe(m.common_retry());

    network.isDown = false;
    await press(m.common_retry());
    await pause(SETTLE_MS);

    expect(screen.queryByRole("alert")).toBeNull();
    // In place of the button that was pressed.
    expect(document.activeElement?.textContent).toBe(m.manage_cancel_request());
  });
});
