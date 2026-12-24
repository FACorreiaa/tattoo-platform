import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { Signal } from "@/features/visitor/beacon.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { RenderedRoutes } from "@/testing/renderRoutes.tsx";
import { json, onceThen, stubApi } from "@/testing/stubApi.ts";

import { Gallery } from "./Gallery.tsx";
import { post } from "./galleryFixtures.ts";
import type { PublicPostList, PublicTagGroup } from "./loadStudio.ts";

// The view beacons go to a spy: tests have no `navigator.sendBeacon` (noBeacons.ts).
const beacon = vi.hoisted(() => vi.fn<(slug: string, signal: Signal) => void>());
vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon }));

const GROUPS: PublicTagGroup[] = [
  {
    id: "g-style",
    name: "Estilo",
    target: "post",
    values: [{ id: "00000000-0000-4000-8000-00000000000a", name: "Fine line", count: 2 }],
  },
  {
    id: "g-type",
    name: "Tipo",
    target: "photo",
    values: [{ id: "00000000-0000-4000-8000-00000000000b", name: "Cicatrizada", count: 1 }],
  },
  { target: "post", values: [{ id: "00000000-0000-4000-8000-00000000000c", name: "Rosas", count: 1 }] },
];
const TAGS = "GET /public/studios/demo/tags";
/** A cold lazy import can take longer than `findBy`'s default second on a busy machine. */
const LAZY_MS = 4000;

/** The filter is offered only when there is something to filter by. */
const UNFILTERED: PublicPostList = { items: [post("p1")], applied: [], sort: "recent", filterable: true };

function render(initial: PublicPostList = UNFILTERED, at = "/demo"): RenderedRoutes {
  return renderRoutes({ "/demo": () => <Gallery slug="demo" initial={initial} /> }, at);
}

/** Presses "Filtrar" and returns the open sheet once it has its groups. */
async function open(): Promise<HTMLElement> {
  const button = await screen.findByRole("button", { name: /Filtrar/u });
  button.focus();
  fireEvent.click(button);
  const dialog = await screen.findByRole("dialog", { name: m.studio_gallery_filter_title() }, { timeout: LAZY_MS });
  await within(dialog).findByRole("button", { name: "Fine line" });
  return dialog;
}

/** Each group of the sheet as its name and its values' text. */
function facets(dialog: HTMLElement): (string | null | undefined)[][] {
  return within(dialog)
    .getAllByRole("toolbar")
    .map((group) => {
      const labelId = group.getAttribute("aria-labelledby") ?? "";
      return [document.querySelector(`#${CSS.escape(labelId)}`)?.textContent, group.textContent];
    });
}

function toggle(dialog: HTMLElement, name: string): HTMLElement {
  return within(dialog).getByRole("button", { name });
}

describe("the filter sheet", () => {
  beforeEach(() => {
    beacon.mockClear();
    stubApi({ [TAGS]: json(200, { groups: GROUPS }) });
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("offers one group of toggles per facet, the ungrouped values as Outros", async () => {
    expect.hasAssertions();

    render();
    const dialog = await open();

    expect(facets(dialog)).toStrictEqual([
      ["Estilo", "Fine line"],
      ["Tipo", "Cicatrizada"],
      [m.studio_gallery_other_group(), "Rosas"],
    ]);
  });

  it("starts with the applied tags chosen", async () => {
    expect.hasAssertions();

    render(
      { ...UNFILTERED, applied: [{ id: "00000000-0000-4000-8000-00000000000b", name: "Cicatrizada" }] },
      "/demo?tag=00000000-0000-4000-8000-00000000000b",
    );
    const dialog = await open();

    expect(toggle(dialog, "Cicatrizada").getAttribute("aria-pressed")).toBe("true");
    expect(toggle(dialog, "Fine line").getAttribute("aria-pressed")).toBe("false");
  });

  it("counts a view of a post tag once it is applied, and nothing for a Tipo or a tag taken back", async () => {
    expect.hasAssertions();

    render();
    const dialog = await open();
    fireEvent.click(toggle(dialog, "Cicatrizada"));
    fireEvent.click(toggle(dialog, "Fine line"));
    fireEvent.click(toggle(dialog, "Fine line"));
    fireEvent.click(toggle(dialog, "Rosas"));

    expect(beacon).not.toHaveBeenCalled();

    fireEvent.click(within(dialog).getByRole("button", { name: m.studio_gallery_filter_apply() }));

    expect(beacon.mock.calls).toStrictEqual([
      ["demo", { kind: "style_view", styleId: "00000000-0000-4000-8000-00000000000c" }],
    ]);
  });

  it("counts no view of a tag that was applied already, nor of one closed away", async () => {
    expect.hasAssertions();

    render(
      { ...UNFILTERED, applied: [{ id: "00000000-0000-4000-8000-00000000000a", name: "Fine line" }] },
      "/demo?tag=00000000-0000-4000-8000-00000000000a",
    );
    const dialog = await open();
    fireEvent.click(within(dialog).getByRole("button", { name: m.studio_gallery_filter_apply() }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    const again = await open();
    fireEvent.click(toggle(again, "Rosas"));
    fireEvent.click(within(again).getByRole("button", { name: m.studio_gallery_filter_close() }));

    expect(beacon).not.toHaveBeenCalled();
  });

  it("puts the chosen tags in the URL on Ver trabalhos, closes and returns focus to Filtrar", async () => {
    expect.hasAssertions();

    const { history } = render();
    const dialog = await open();
    fireEvent.click(toggle(dialog, "Fine line"));
    fireEvent.click(toggle(dialog, "Cicatrizada"));

    expect(history.location.search).toBe("");

    fireEvent.click(within(dialog).getByRole("button", { name: m.studio_gallery_filter_apply() }));
    await waitFor(() => {
      expect(history.location.search).toBe(
        "?tag=00000000-0000-4000-8000-00000000000a&tag=00000000-0000-4000-8000-00000000000b",
      );
    });
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(document.activeElement).toBe(screen.getByRole("button", { name: m.studio_gallery_filter() }));
  });

  // The API ignores ids it does not know, and applies 20 at most: dead ones would push every pick out.
  it("drops from the URL the ids that are neither on offer nor applied", async () => {
    expect.hasAssertions();

    const dead = [...Array.from({ length: 20 }).keys()].map(
      (index) => `tag=10000000-0000-4000-8000-${String(index).padStart(12, "0")}`,
    );
    const { history } = render(UNFILTERED, `/demo?${dead.join("&")}`);
    const dialog = await open();
    fireEvent.click(toggle(dialog, "Fine line"));
    fireEvent.click(within(dialog).getByRole("button", { name: m.studio_gallery_filter_apply() }));

    await waitFor(() => {
      expect(history.location.search).toBe("?tag=00000000-0000-4000-8000-00000000000a");
    });
  });

  it("changes nothing when closed, forgets the picks and returns focus", async () => {
    expect.hasAssertions();

    const { history } = render();
    const dialog = await open();
    fireEvent.click(toggle(dialog, "Fine line"));
    fireEvent.click(within(dialog).getByRole("button", { name: m.studio_gallery_filter_close() }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(history.location.search).toBe("");
    expect(document.activeElement).toBe(screen.getByRole("button", { name: m.studio_gallery_filter() }));
    expect(toggle(await open(), "Fine line").getAttribute("aria-pressed")).toBe("false");
  });

  it("says when the filters cannot be loaded, and asks again the next time it opens", async () => {
    expect.hasAssertions();

    stubApi({ [TAGS]: onceThen(json(500, { code: "internal", message: "x" }), json(200, { groups: GROUPS })) });
    render();
    fireEvent.click(await screen.findByRole("button", { name: m.studio_gallery_filter() }));
    const alert = await screen.findByRole("alert", undefined, { timeout: LAZY_MS });

    expect(alert.textContent).toBe(m.studio_gallery_tags_failed());

    fireEvent.click(screen.getByRole("button", { name: m.studio_gallery_filter_close() }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    await expect(open()).resolves.toBeDefined();
  });
});
