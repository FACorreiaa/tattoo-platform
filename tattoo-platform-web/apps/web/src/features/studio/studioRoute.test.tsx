import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { held, pause } from "@/testing/stubApi.ts";
import type { SeenRequest } from "@/testing/stubApi.ts";

import type { loadFilterSheet } from "./loadFilterSheet.ts";
import { forgetVisit } from "./loadStudio.ts";
import {
  BOTH,
  chip,
  FINE,
  filterButton,
  HEALED,
  hold,
  LAZY,
  release,
  sheetDialog,
  startServer,
  STUDIO,
  visit,
} from "./studioRouteHarness.tsx";

// The studio route on a slow connection: quick changes, what shows meanwhile, and the sheet's chunk.

vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon: vi.fn<() => void>() }));

const chunk = vi.hoisted(() => vi.fn<typeof loadFilterSheet>());
vi.mock(import("./loadFilterSheet.ts"), () => ({ loadFilterSheet: chunk }));

const SLOW_MS = 1500;

function moreButton(): HTMLElement {
  return screen.getByRole("button", { name: m.studio_gallery_more() });
}

describe("the studio route", () => {
  const api: { seen: SeenRequest[] } = { seen: [] };

  beforeEach(() => {
    chunk.mockReset();
    chunk.mockReturnValue(import("./FilterSheet.tsx"));
    api.seen = startServer();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    forgetVisit();
  });

  describe("quick changes", () => {
    it("removes both tags when the second chip is pressed before the first answer", async () => {
      expect.hasAssertions();

      const history = await visit(BOTH);
      hold();
      fireEvent.click(chip(FINE.name));
      fireEvent.click(chip(HEALED.name));
      await release();

      expect(history.location.search).toBe("");
      expect(screen.queryByRole("button", { name: m.studio_gallery_clear() })).toBeNull();
    });

    it("starts a sheet that opens during a load from the tags on their way", async () => {
      expect.hasAssertions();

      // The chunk arrives when the test says so.
      const arrival = held();
      chunk.mockImplementationOnce(async () => {
        await arrival.handler(new Request("http://chunk.test"));
        return import("./FilterSheet.tsx");
      });
      await visit(BOTH);
      fireEvent.click(filterButton());
      hold();
      fireEvent.click(chip(FINE.name));
      await act(async () => {
        arrival.release(new Response());
        await pause(20);
      });
      const dialog = await sheetDialog();
      const fine = await within(dialog).findByRole("button", { name: FINE.name });

      expect(fine.getAttribute("aria-pressed")).toBe("false");
      expect(within(dialog).getByRole("button", { name: HEALED.name }).getAttribute("aria-pressed")).toBe("true");
    });
  });

  describe("while a filter loads", () => {
    it("shows Filtrar and Ver mais as pending, and Ver mais asks for nothing", async () => {
      expect.hasAssertions();

      await visit(BOTH);

      expect(filterButton().getAttribute("aria-busy")).toBeNull();

      hold();
      fireEvent.click(chip(FINE.name));

      await waitFor(() => {
        expect(filterButton().getAttribute("aria-busy")).toBe("true");
      });

      expect(moreButton().getAttribute("aria-busy")).toBe("true");
      expect(document.activeElement).toBe(filterButton());

      const before = api.seen.length;
      fireEvent.click(moreButton());

      expect(api.seen).toHaveLength(before);

      await release();
      await waitFor(() => {
        expect(filterButton().getAttribute("aria-busy")).toBeNull();
      });

      expect(moreButton().getAttribute("aria-busy")).toBeNull();
    });
  });

  describe("when a load is slow", () => {
    // Past the second after which the router would show a route's pending page, if it had one.
    it("keeps the page and its tiles on screen", { timeout: 10_000 }, async () => {
      expect.hasAssertions();

      await visit(BOTH);
      hold();
      fireEvent.click(chip(FINE.name));
      await act(async () => {
        await pause(SLOW_MS);
      });

      expect(screen.getByRole("heading", { level: 1, name: STUDIO.name })).toBeDefined();
      expect(screen.getByRole("img", { name: "Trabalho p2" })).toBeDefined();
      expect(document.activeElement).toBe(filterButton());

      await release();
    });
  });

  describe("when the filter sheet's chunk fails", () => {
    it("says so on the page, and a second press opens the sheet", async () => {
      expect.hasAssertions();

      chunk.mockRejectedValueOnce(new TypeError("Failed to fetch dynamically imported module"));
      await visit("/demo");
      fireEvent.click(filterButton());
      const alert = await screen.findByRole("alert", undefined, LAZY);

      expect(alert.textContent).toBe(m.studio_gallery_tags_failed());
      expect(screen.getByRole("heading", { level: 1, name: STUDIO.name })).toBeDefined();
      expect(screen.getByRole("img", { name: /Trabalho/u })).toBeDefined();

      fireEvent.click(filterButton());

      await expect(sheetDialog()).resolves.toBeDefined();
      expect(screen.queryByText(m.studio_gallery_tags_failed())).toBeNull();
    });

    it("shows Filtrar as pending while the chunk is on its way", async () => {
      expect.hasAssertions();

      // A chunk that never arrives.
      const arrival = held();
      chunk.mockImplementationOnce(async () => {
        await arrival.handler(new Request("http://chunk.test"));
        return import("./FilterSheet.tsx");
      });
      await visit("/demo");
      fireEvent.click(filterButton());

      await waitFor(() => {
        expect(filterButton().getAttribute("aria-busy")).toBe("true");
      });
    });
  });
});
