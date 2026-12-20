import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import type { Signal } from "@/features/visitor/beacon.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { Gallery } from "./Gallery.tsx";
import type { PublicPost, PublicPostList } from "./loadStudio.ts";

// The view beacons go to a spy: the test DOM has no `navigator.sendBeacon`.
const beacon = vi.hoisted(() => vi.fn<(slug: string, signal: Signal) => void>());
vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon }));

/** What a page says about the filter when none is set. */
const UNFILTERED: Pick<PublicPostList, "applied" | "sort"> = { applied: [], sort: "recent" };

function post(id: string, overrides: Partial<PublicPost> = {}): PublicPost {
  return {
    id,
    caption: "",
    publishedAt: "2026-12-01T10:00:00Z",
    styles: [],
    cover: 0,
    images: [
      {
        width: 1200,
        height: 1800,
        alt: `Trabalho ${id}`,
        sources: [
          { box: 400, width: 267, height: 400, url: `/api/public/media/demo/${id}/400.jpg` },
          { box: 800, width: 533, height: 800, url: `/api/public/media/demo/${id}/800.jpg` },
          { box: 1600, width: 1067, height: 1600, url: `/api/public/media/demo/${id}/1600.jpg` },
        ],
      },
      {
        width: 800,
        height: 600,
        alt: `Segunda ${id}`,
        sources: [{ box: 400, width: 400, height: 300, url: `/api/public/media/demo/${id}-2/400.jpg` }],
      },
    ],
    ...overrides,
  };
}

function renderGallery(initial: PublicPostList): void {
  renderRoutes({ "/demo": () => <Gallery slug="demo" initial={initial} /> }, "/demo");
}

describe(Gallery, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows each post's first image with a srcset of the variants' real widths", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1")] });
    const image = await screen.findByRole("img", { name: "Trabalho p1" });

    expect(image.getAttribute("srcset")).toBe(
      "/api/public/media/demo/p1/400.jpg 267w, /api/public/media/demo/p1/800.jpg 533w, /api/public/media/demo/p1/1600.jpg 1067w",
    );
    expect(image.getAttribute("sizes")).not.toBeNull();
    expect(screen.queryByRole("img", { name: "Segunda p1" })).toBeNull();
  });

  it("sizes each tile from its image so the page does not shift, and loads it lazily", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1")] });
    const image = await screen.findByRole("img", { name: "Trabalho p1" });

    expect(image.getAttribute("width")).toBe("1200");
    expect(image.getAttribute("height")).toBe("1800");
    expect(image.getAttribute("loading")).toBe("lazy");
  });

  it("links each tile to its post page", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1"), post("p2")] });
    const link = await screen.findByRole("link", { name: "Trabalho p2" });

    expect(link.getAttribute("href")).toBe("/demo/p/p2");
  });

  it("takes alt text from the API and never leaves one empty", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1"), post("p2"), post("p3")] });
    await screen.findByRole("img", { name: "Trabalho p3" });
    const alts = [...document.querySelectorAll("img")].map((image) => image.alt);

    // Columns are filled shortest first, so the document order is by column, not by date.
    expect(alts.toSorted((left, right) => left.localeCompare(right))).toStrictEqual([
      "Trabalho p1",
      "Trabalho p2",
      "Trabalho p3",
    ]);
  });

  it("offers no more when the API gave no cursor", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1")] });
    await screen.findByRole("img", { name: "Trabalho p1" });

    expect(screen.queryByRole("button", { name: m.studio_gallery_more() })).toBeNull();
  });

  it("loads the next page after the cursor and adds it, then stops offering more", async () => {
    expect.hasAssertions();

    const seen = stubApi({ "GET /public/studios/demo/posts": json(200, { items: [post("p3")] }) });
    renderGallery({ ...UNFILTERED, items: [post("p1"), post("p2")], nextCursor: "c1" });
    fireEvent.click(await screen.findByRole("button", { name: m.studio_gallery_more() }));
    const added = await screen.findByRole("link", { name: "Trabalho p3" });

    expect(screen.getAllByRole("img")).toHaveLength(3);
    expect(seen.map((request) => `${request.key}${request.query}`)).toStrictEqual([
      "GET /public/studios/demo/posts?cursor=c1",
    ]);

    await waitFor(() => {
      expect(screen.queryByRole("button", { name: m.studio_gallery_more() })).toBeNull();
    });

    expect(document.activeElement).toBe(added);
  });

  it("says so when the next page fails, and keeps the button to try again", async () => {
    expect.hasAssertions();

    stubApi({ "GET /public/studios/demo/posts": json(500, { code: "internal", message: "x" }) });
    renderGallery({ ...UNFILTERED, items: [post("p1")], nextCursor: "c1" });
    fireEvent.click(await screen.findByRole("button", { name: m.studio_gallery_more() }));
    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(m.studio_gallery_more_failed());
    expect(screen.getByRole("button", { name: m.studio_gallery_more() })).toBeDefined();
  });

  describe("style chips", () => {
    const FINE = { id: "s-fine", name: "Fine line" };
    const BLACK = { id: "s-black", name: "Blackwork" };

    it("offers no chips when no post has a style", async () => {
      expect.hasAssertions();

      renderGallery({ ...UNFILTERED, items: [post("p1")] });
      await screen.findByRole("img", { name: "Trabalho p1" });

      expect(screen.queryByRole("radiogroup", { name: m.studio_gallery_styles() })).toBeNull();
    });

    it("builds one chip per style present on the posts, after an all chip that starts on", async () => {
      expect.hasAssertions();

      renderGallery({
        ...UNFILTERED,
        items: [post("p1", { styles: [FINE, BLACK] }), post("p2", { styles: [FINE] })],
      });
      await screen.findByRole("img", { name: "Trabalho p1" });

      const group = screen.getByRole("radiogroup", { name: m.studio_gallery_styles() });
      const chips = within(group).getAllByRole("radio");

      expect(chips.map((chip) => chip.textContent)).toStrictEqual([
        m.studio_gallery_style_all(),
        "Fine line",
        "Blackwork",
      ]);
      expect(screen.getByRole("radio", { name: m.studio_gallery_style_all() }).getAttribute("aria-checked")).toBe(
        "true",
      );
    });

    it("asks the API for one style and shows only what it answers, then goes back to all", async () => {
      expect.hasAssertions();

      const seen = stubApi({
        "GET /public/studios/demo/posts": json(200, { items: [post("p2", { styles: [FINE] })] }),
      });
      renderGallery({ ...UNFILTERED, items: [post("p1", { styles: [BLACK] }), post("p2", { styles: [FINE] })] });
      fireEvent.click(await screen.findByRole("radio", { name: "Fine line" }));
      await waitFor(() => {
        expect(screen.queryByRole("img", { name: "Trabalho p1" })).toBeNull();
      });

      expect(seen.map((request) => request.query)).toStrictEqual([`?style=${FINE.id}`]);
      expect(screen.getByRole("img", { name: "Trabalho p2" })).toBeDefined();
      // The chips stay, so another style can be picked.
      expect(screen.getByRole("radio", { name: "Blackwork" })).toBeDefined();

      fireEvent.click(screen.getByRole("radio", { name: m.studio_gallery_style_all() }));

      await expect(screen.findByRole("img", { name: "Trabalho p1" })).resolves.toBeDefined();
    });

    it("tells the API a style was viewed when its chip is picked, and nothing for all", async () => {
      expect.hasAssertions();

      beacon.mockClear();
      stubApi({ "GET /public/studios/demo/posts": json(200, { items: [post("p2", { styles: [FINE] })] }) });
      renderGallery({ ...UNFILTERED, items: [post("p1", { styles: [BLACK] }), post("p2", { styles: [FINE] })] });
      await screen.findByRole("img", { name: "Trabalho p1" });

      expect(beacon).not.toHaveBeenCalled();

      fireEvent.click(screen.getByRole("radio", { name: "Fine line" }));
      await waitFor(() => {
        expect(screen.queryByRole("img", { name: "Trabalho p1" })).toBeNull();
      });
      fireEvent.click(screen.getByRole("radio", { name: m.studio_gallery_style_all() }));
      await screen.findByRole("img", { name: "Trabalho p1" });

      expect(beacon.mock.calls).toStrictEqual([["demo", { kind: "style_view", styleId: FINE.id }]]);
    });

    it("sends the chosen style with the next page's cursor", async () => {
      expect.hasAssertions();

      const second = { ...UNFILTERED, items: [post("p2", { styles: [FINE] })], nextCursor: "c2" };
      const third = { ...UNFILTERED, items: [post("p3", { styles: [FINE] })] };
      const seen = stubApi({
        "GET /public/studios/demo/posts": onceThen(json(200, second), json(200, third)),
      });
      renderGallery({ ...UNFILTERED, items: [post("p1", { styles: [FINE] })] });
      fireEvent.click(await screen.findByRole("radio", { name: "Fine line" }));
      fireEvent.click(await screen.findByRole("button", { name: m.studio_gallery_more() }));
      await screen.findByRole("link", { name: "Trabalho p3" });

      expect(seen.map((request) => request.query)).toStrictEqual([`?style=${FINE.id}`, `?cursor=c2&style=${FINE.id}`]);
    });

    it("says so when the filter fails, and keeps what was shown", async () => {
      expect.hasAssertions();

      stubApi({ "GET /public/studios/demo/posts": json(500, { code: "internal", message: "x" }) });
      renderGallery({ ...UNFILTERED, items: [post("p1", { styles: [FINE] })] });
      fireEvent.click(await screen.findByRole("radio", { name: "Fine line" }));

      const alert = await screen.findByRole("alert");

      expect(alert.textContent).toBe(m.studio_gallery_filter_failed());
      expect(screen.getByRole("img", { name: "Trabalho p1" })).toBeDefined();
    });
  });
});
