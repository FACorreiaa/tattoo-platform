import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { useCallback, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { held, json, pause, stubApi } from "@/testing/stubApi.ts";

import type { FilterSheet } from "./FilterSheet.tsx";
import { Gallery } from "./Gallery.tsx";
import { post, UNFILTERED } from "./galleryFixtures.ts";
import type { PublicPostList } from "./loadStudio.ts";

// The filter sheet is its own chunk, tested in FilterSheet.test.tsx: here only whether it was asked for.
const sheet = vi.hoisted(() => vi.fn<typeof FilterSheet>());
vi.mock(import("./FilterSheet.tsx"), () => ({ FilterSheet: sheet }));

const FINE = { id: "00000000-0000-4000-8000-00000000000a", name: "Fine line" };
const HEALED = { id: "00000000-0000-4000-8000-00000000000b", name: "Cicatrizada" };
const FILTERED: PublicPostList = { items: [post("p1")], applied: [FINE, HEALED], sort: "recent" };
const START = "/demo?tag=00000000-0000-4000-8000-00000000000a&tag=00000000-0000-4000-8000-00000000000b&tag=junk";

function chip(name: string): HTMLElement {
  return screen.getByRole("button", { name: m.studio_gallery_remove_tag({ name }) });
}

function filterButton(count: number): HTMLElement {
  const name = count === 0 ? m.studio_gallery_filter() : m.studio_gallery_filter_count({ count: String(count) });
  return screen.getByRole("button", { name });
}

const RELOAD = "loader answers";

/** A post whose only tag is its first photo's Tipo. */
function typed(id: string, tag: typeof HEALED): ReturnType<typeof post> {
  const plain = post(id);
  const [first] = plain.images;
  return { ...plain, images: first === undefined ? [] : [{ ...first, tag }] };
}

function renderGallery(initial: PublicPostList | undefined, at = "/demo"): RenderedRoutes {
  return renderRoutes({ "/demo": () => <Gallery slug="demo" initial={initial} /> }, at);
}

/** The gallery as the route drives it: the button stands for the loader answering a changed URL. */
function renderReloading(first: PublicPostList, then: PublicPostList | undefined): void {
  function Page(): ReactElement {
    const [initial, setInitial] = useState<PublicPostList | undefined>(first);
    const reload = useCallback(() => {
      setInitial(then);
    }, []);
    return (
      <>
        <button type="button" onClick={reload}>
          {RELOAD}
        </button>
        <Gallery slug="demo" initial={initial} />
      </>
    );
  }
  renderRoutes({ "/demo": Page }, "/demo");
}

describe("the gallery's filters", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("counts the applied tags and offers each as a removable chip, not what the URL says", async () => {
    expect.hasAssertions();

    renderGallery(FILTERED, START);
    await screen.findByRole("img", { name: "Trabalho p1" });

    expect(filterButton(2)).toBeDefined();
    expect(chip("Fine line")).toBeDefined();
    expect(chip("Cicatrizada")).toBeDefined();
    expect(screen.getAllByRole("button")).toHaveLength(4);
  });

  it("has no chips and no empty state without a filter", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1", { styles: [FINE] })] });
    await screen.findByRole("button", { name: m.studio_gallery_filter() });

    expect(screen.queryByRole("button", { name: m.studio_gallery_clear() })).toBeNull();
    expect(screen.queryByRole("button", { name: m.studio_gallery_clear_filters() })).toBeNull();
  });

  it("removes one tag from the URL, keeping the rest, and leaves focus on the filter button", async () => {
    expect.hasAssertions();

    const { history } = renderGallery(FILTERED, START);
    await screen.findByRole("img", { name: "Trabalho p1" });
    fireEvent.click(chip("Fine line"));

    await waitFor(() => {
      expect(history.location.search).toBe("?tag=00000000-0000-4000-8000-00000000000b");
    });

    expect(document.activeElement).toBe(filterButton(2));
  });

  it("clears every tag, the ignored ones too", async () => {
    expect.hasAssertions();

    const { history } = renderGallery(FILTERED, START);
    await screen.findByRole("img", { name: "Trabalho p1" });
    fireEvent.click(screen.getByRole("button", { name: m.studio_gallery_clear() }));

    await waitFor(() => {
      expect(history.location.search).toBe("");
    });

    expect(document.activeElement).toBe(filterButton(2));
  });

  it("says no work matches and offers to clear the filters", async () => {
    expect.hasAssertions();

    const { history } = renderGallery({ ...FILTERED, items: [] }, START);
    const clear = await screen.findByRole("button", { name: m.studio_gallery_clear_filters() });

    expect(screen.getByRole("status").textContent).toBe(m.studio_gallery_empty());

    fireEvent.click(clear);
    await waitFor(() => {
      expect(history.location.search).toBe("");
    });

    expect(document.activeElement).toBe(filterButton(2));
  });

  it("announces how many works are shown", async () => {
    expect.hasAssertions();

    renderGallery(FILTERED, START);
    await screen.findByRole("img", { name: "Trabalho p1" });

    expect(screen.getByRole("status").textContent).toBe(m.studio_gallery_shown({ count: "1" }));
  });

  it("sends the applied tags and the sort with the next page's cursor", async () => {
    expect.hasAssertions();

    const seen = stubApi({ "GET /public/studios/demo/posts": json(200, { items: [post("p3")] }) });
    renderGallery(
      { ...FILTERED, nextCursor: "c2" },
      "/demo?tag=00000000-0000-4000-8000-00000000000a&tag=00000000-0000-4000-8000-00000000000b&sort=recent",
    );
    fireEvent.click(await screen.findByRole("button", { name: m.studio_gallery_more() }));
    await screen.findByRole("link", { name: "Trabalho p3" });

    expect(seen.map((request) => request.query)).toStrictEqual([
      "?cursor=c2&tag=00000000-0000-4000-8000-00000000000a&tag=00000000-0000-4000-8000-00000000000b&sort=recent",
    ]);
  });

  it("shows the new first page when the loader answers, and drops a late next page of the old one", async () => {
    expect.hasAssertions();

    const next = held();
    stubApi({ "GET /public/studios/demo/posts": next.handler });
    renderReloading({ ...UNFILTERED, items: [post("p1")], nextCursor: "c1" }, { ...FILTERED, items: [post("p9")] });
    fireEvent.click(await screen.findByRole("button", { name: m.studio_gallery_more() }));
    fireEvent.click(screen.getByRole("button", { name: RELOAD }));
    await screen.findByRole("img", { name: "Trabalho p9" });
    await act(async () => {
      next.release(Response.json({ items: [post("p3")] }));
      await pause(20);
    });

    expect(screen.getAllByRole("img").map((image) => image.getAttribute("alt"))).toStrictEqual(["Trabalho p9"]);
  });

  it("says so when the filtered page failed, and keeps what was shown", async () => {
    expect.hasAssertions();

    renderReloading({ ...UNFILTERED, items: [post("p1")] }, undefined);
    await screen.findByRole("img", { name: "Trabalho p1" });
    fireEvent.click(screen.getByRole("button", { name: RELOAD }));

    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(m.studio_gallery_filter_failed());
    expect(screen.getByRole("img", { name: "Trabalho p1" })).toBeDefined();
  });

  it("says a shared link's page failed, without claiming nothing matches, and offers to clear", async () => {
    expect.hasAssertions();

    renderGallery(undefined, START);

    const alert = await screen.findByRole("alert");

    expect(alert.textContent).toBe(m.studio_gallery_filter_failed());
    expect(screen.queryByText(m.studio_gallery_empty())).toBeNull();
    expect(screen.getByRole("button", { name: m.studio_gallery_clear_filters() })).toBeDefined();
  });

  it("loads the filter sheet only once Filtrar is pressed", async () => {
    expect.hasAssertions();

    sheet.mockClear();
    renderGallery(FILTERED, START);
    await screen.findByRole("img", { name: "Trabalho p1" });

    expect(sheet).not.toHaveBeenCalled();

    fireEvent.click(filterButton(2));

    await waitFor(() => {
      expect(sheet).toHaveBeenCalledWith(expect.objectContaining({ open: true }), undefined);
    });
  });

  it("offers no filter when no post carries a tag", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [post("p1"), post("p2")] });
    await screen.findByRole("img", { name: "Trabalho p1" });

    expect(screen.queryByRole("button", { name: m.studio_gallery_filter() })).toBeNull();
  });

  it("offers the filter when a photo's Tipo is the only tag", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [typed("p1", HEALED)] });
    await screen.findByRole("img", { name: "Trabalho p1" });

    expect(filterButton(0)).toBeDefined();
  });

  it("offers the filter on a filtered address with no results", async () => {
    expect.hasAssertions();

    renderGallery({ ...UNFILTERED, items: [] }, START);

    await expect(screen.findByRole("button", { name: m.studio_gallery_filter() })).resolves.toBeDefined();
  });

  it("keeps the filter button once shown, when the next answer has no tags", async () => {
    expect.hasAssertions();

    renderReloading({ ...UNFILTERED, items: [post("p1", { styles: [FINE] })] }, { ...UNFILTERED, items: [post("p9")] });
    await screen.findByRole("button", { name: m.studio_gallery_filter() });
    fireEvent.click(screen.getByRole("button", { name: RELOAD }));
    await screen.findByRole("img", { name: "Trabalho p9" });

    expect(filterButton(0)).toBeDefined();
  });
});
