import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { Gallery } from "./Gallery.tsx";
import { post, UNFILTERED } from "./galleryFixtures.ts";
import type { PublicPostList } from "./loadStudio.ts";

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

  it("prints a post's title and its styles below the photo, and nothing when it has neither", async () => {
    expect.hasAssertions();

    const styles = [
      { id: "s1", name: "Linha fina" },
      { id: "s2", name: "Botânico" },
    ];
    renderGallery({ ...UNFILTERED, items: [post("p1", { title: "Rosa", styles }), post("p2")] });
    const titled = await screen.findByRole("link", { name: "Trabalho p1" });
    const bare = screen.getByRole("link", { name: "Trabalho p2" });

    expect(titled.closest("li")?.textContent).toBe("RosaLinha fina, Botânico");
    expect(bare.closest("li")?.textContent).toBe("");
  });

  it("does not read the title out twice when it is also the photo's description", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1", { title: "Trabalho p1" })] });

    const title = await screen.findByText("Trabalho p1");

    expect(title.getAttribute("aria-hidden")).toBe("true");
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

  it("shows the cover image on the tile", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1", { cover: 1 })] });

    await expect(screen.findByRole("img", { name: "Segunda p1" })).resolves.toBeDefined();
    expect(screen.queryByRole("img", { name: "Trabalho p1" })).toBeNull();
  });
});
