import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import { forgetVisit } from "./loadStudio.ts";
import {
  BOTH,
  chip,
  FINE,
  filterButton,
  HEALED,
  LAZY,
  server,
  startServer,
  STUDIO,
  visit,
} from "./studioRouteHarness.tsx";

// The studio route when the network drops under a visitor who already has the page.

vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon: vi.fn<() => void>() }));

function retryButton(): HTMLElement {
  return screen.getByRole("button", { name: m.common_retry() });
}

/** The page still shows, saying that the change did not load; returns what says it. */
async function failed(): Promise<HTMLElement> {
  const alert = await screen.findByRole("alert", undefined, LAZY);

  expect(alert.textContent).toBe(m.studio_gallery_filter_failed());
  expect(screen.getByRole("heading", { level: 1, name: STUDIO.name })).toBeDefined();
  expect(screen.getByRole("img", { name: /Trabalho/u })).toBeDefined();

  return alert;
}

describe("the studio route", () => {
  beforeEach(() => {
    startServer();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    forgetVisit();
  });

  describe("with no network", () => {
    it("keeps the page when a filter change fails, and says so again when the retry fails", async () => {
      expect.hasAssertions();

      await visit(BOTH);
      server.studioDown = true;
      server.postsDown = true;
      fireEvent.click(chip(FINE.name));
      const first = await failed();
      fireEvent.click(retryButton());

      await waitFor(() => {
        expect(screen.getByRole("alert")).not.toBe(first);
      });
      await failed();

      expect(screen.getByRole("button", { name: m.studio_gallery_more() })).toBeDefined();
    });

    it("loads the same address again on retry, once back", async () => {
      expect.hasAssertions();

      const history = await visit(BOTH);
      server.studioDown = true;
      server.postsDown = true;
      fireEvent.click(chip(FINE.name));
      await failed();
      server.studioDown = false;
      server.postsDown = false;
      retryButton().focus();
      fireEvent.click(retryButton());

      await waitFor(() => {
        expect(screen.queryByRole("alert")).toBeNull();
      });

      expect(history.location.search).toBe(`?tag=${HEALED.id}`);
      expect(screen.queryByRole("button", { name: m.common_retry() })).toBeNull();
      expect(screen.queryByRole("button", { name: m.studio_gallery_remove_tag({ name: FINE.name }) })).toBeNull();
      expect(document.activeElement).toBe(filterButton());
    });

    it("keeps the page when 'Limpar' cannot load the posts, with no filters to clear", async () => {
      expect.hasAssertions();

      const history = await visit(BOTH);
      server.postsDown = true;
      fireEvent.click(screen.getByRole("button", { name: m.studio_gallery_clear() }));
      await failed();

      expect(history.location.search).toBe("");
      expect(retryButton()).toBeDefined();
      expect(screen.queryByRole("button", { name: m.studio_gallery_clear_filters() })).toBeNull();
    });
  });
});
