import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import type { Signal } from "@/features/visitor/beacon.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import type { PostPageLookup, PublicImage, PublicPost, PublicStudio } from "./loadStudio.ts";
import { PostRoute } from "./PostRoute.tsx";

// The view beacons go to a spy: tests have no `navigator.sendBeacon` (noBeacons.ts).
const beacon = vi.hoisted(() => vi.fn<(slug: string, signal: Signal) => void>());
vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon }));

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
};

function image(name: string, width: number, height: number): PublicImage {
  return {
    width,
    height,
    alt: name,
    sources: [{ box: 400, width: 400, height: (400 * height) / width, url: `/api/public/media/demo/${name}/400.jpg` }],
  };
}

const POST: PublicPost = {
  id: "p1",
  title: "Rosa fina",
  caption: "Primeira sessão.\nCicatrizada em março.",
  credit: "Rita Ink",
  publishedAt: "2026-12-01T10:00:00Z",
  images: [image("um", 600, 800), image("dois", 800, 600), image("tres", 700, 700)],
  styles: [],
  cover: 0,
};

/** A cold lazy import can take longer than `findBy`'s default second on a busy machine. */
const LAZY_MS = 4000;

/** The post with a Tipo on its second photo. */
const TYPED_POST: PublicPost = {
  ...POST,
  images: POST.images.map((each) => (each.alt === "dois" ? { ...each, tag: { id: "t1", name: "Cicatrizada" } } : each)),
};

function Studio(): string {
  return "studio";
}

function renderPost(lookup: PostPageLookup): void {
  function Page(): ReturnType<typeof PostRoute> {
    return <PostRoute lookup={lookup} />;
  }
  renderRoutes({ "/demo/p/p1": Page, "/demo": Studio }, "/demo/p/p1");
}

/** Every image on the page, in document order. */
async function images(): Promise<HTMLImageElement[]> {
  await screen.findByRole("img", { name: "tres" });
  return [...document.querySelectorAll("img")];
}

describe(PostRoute, () => {
  beforeEach(() => {
    beacon.mockClear();
    // The footer asks who the visitor is; unlisted, the API answers 404 and they are unknown.
    stubApi({});
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("tells the API the post was viewed", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: POST });
    await images();

    // StrictMode runs the effect twice in tests; the API counts a client's view once a day either way.
    expect(beacon).toHaveBeenCalledWith("demo", { kind: "post_view", postId: "p1" });
  });

  it("sends no view for a post that is not there", async () => {
    expect.hasAssertions();

    renderPost({ found: false, studio: STUDIO });
    await screen.findByRole("heading", { level: 1, name: m.post_not_found_title() });

    expect(beacon).not.toHaveBeenCalled();
  });

  it("offers a visitor who shares their views the way out, in the footer", async () => {
    expect.assertions(1);

    stubApi({ "GET /public/studios/demo/visitor": json(200, { known: true, firstName: "Ana", consent: "granted" }) });
    renderPost({ found: true, studio: STUDIO, post: POST });

    await expect(
      screen.findByRole("button", { name: m.visitor_withdraw() }, { timeout: LAZY_MS }),
    ).resolves.toBeDefined();
  });

  it("shows every image in order, each sized from its own image", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: POST });
    const shown = await images();

    expect(shown.map((element) => element.getAttribute("alt"))).toStrictEqual(["um", "dois", "tres"]);
    expect(shown.map((element) => [element.getAttribute("width"), element.getAttribute("height")])).toStrictEqual([
      ["600", "800"],
      ["800", "600"],
      ["700", "700"],
    ]);
    expect(shown[0]?.getAttribute("srcset")).toBe("/api/public/media/demo/um/400.jpg 400w");
  });

  it("loads the first image first and the rest lazily", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: POST });
    const [first, second] = await images();

    expect(first?.getAttribute("loading")).not.toBe("lazy");
    expect(first?.getAttribute("fetchpriority")).toBe("high");
    expect(second?.getAttribute("loading")).toBe("lazy");
  });

  it("titles the post, keeps the caption's line breaks and credits the artist", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: POST });
    const heading = await screen.findByRole("heading", { level: 1 });
    const caption = screen.getByText(/Primeira sessão/u);

    expect(heading.textContent).toBe("Rosa fina");
    expect(caption.textContent).toBe("Primeira sessão.\nCicatrizada em março.");
    expect(caption.classList.contains("whitespace-pre-line")).toBe(true);
    expect(screen.getByText(m.post_credit({ credit: "Rita Ink" }))).toBeDefined();
  });

  it("names an untitled post after the studio for screen readers", async () => {
    expect.hasAssertions();

    const { title: _title, credit: _credit, ...untitled } = POST;
    renderPost({ found: true, studio: STUDIO, post: untitled });
    const heading = await screen.findByRole("heading", { level: 1 });

    expect(heading.textContent).toBe(m.post_untitled({ studio: STUDIO.name }));
    expect(screen.queryByText(m.post_credit({ credit: "Rita Ink" }))).toBeNull();
  });

  it("links back to the studio", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: POST });
    const back = await screen.findByRole("link", { name: m.post_back({ studio: STUDIO.name }) });

    expect(back.getAttribute("href")).toBe("/demo");
  });

  it("says the post is gone, with the way back, when the studio has no such post", async () => {
    expect.hasAssertions();

    renderPost({ found: false, studio: STUDIO });
    const heading = await screen.findByRole("heading", { level: 1 });

    expect(heading.textContent).toBe(m.post_not_found_title());
    expect(screen.getByRole("link", { name: m.post_back({ studio: STUDIO.name }) }).getAttribute("href")).toBe("/demo");
  });

  it("says the studio is unknown when the slug is", async () => {
    expect.hasAssertions();

    renderPost({ found: false });
    const heading = await screen.findByRole("heading", { level: 1 });

    expect(heading.textContent).toBe(m.studio_not_found_title());
  });

  it("names the post's styles, and shows nothing when it has none", async () => {
    expect.hasAssertions();

    renderPost({
      found: true,
      studio: STUDIO,
      post: {
        ...POST,
        styles: [
          { id: "s1", name: "Fine line" },
          { id: "s2", name: "Blackwork" },
        ],
      },
    });
    await images();
    const list = screen.getByRole("list", { name: m.post_styles_public() });

    expect(
      within(list)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toStrictEqual(["Fine line", "Blackwork"]);
  });

  it("links each tag to the studio's gallery filtered by it", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: { ...POST, styles: [{ id: "s1", name: "Fine line" }] } });
    await images();
    const link = within(screen.getByRole("list", { name: m.post_styles_public() })).getByRole("link", {
      name: "Fine line",
    });

    expect(link.getAttribute("href")).toBe("/demo?tag=s1");
  });

  it("shows a photo's Tipo under that photo only", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: TYPED_POST });
    const shown = await images();

    expect(screen.getAllByText("Cicatrizada")).toHaveLength(1);
    expect(shown[1]?.parentElement?.textContent).toBe("Cicatrizada");
    expect(shown[0]?.parentElement?.textContent).toBe("");
  });

  it("has no styles list for a post without styles", async () => {
    expect.hasAssertions();

    renderPost({ found: true, studio: STUDIO, post: POST });
    await images();

    expect(screen.queryByRole("list", { name: m.post_styles_public() })).toBeNull();
  });
});
