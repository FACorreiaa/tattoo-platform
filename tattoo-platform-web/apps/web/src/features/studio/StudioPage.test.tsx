import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { restoreHostZone, setHostZone } from "@/testing/hostZone.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import type { PublicImage, PublicPostList, PublicStudio, StudioPageLookup } from "./loadStudio.ts";
import { StudioRoute } from "./StudioRoute.tsx";

const COVER: PublicImage = {
  width: 1600,
  height: 1000,
  alt: "Estúdio Tinta Demo",
  sources: [
    { box: 400, width: 400, height: 250, url: "/api/public/media/demo/cover/400.jpg" },
    { box: 1600, width: 1600, height: 1000, url: "/api/public/media/demo/cover/1600.jpg" },
  ],
};

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
};

const NO_POSTS: PublicPostList = { items: [], applied: [], sort: "recent" };

const ONE_POST: PublicPostList = {
  items: [
    {
      id: "p1",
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
    },
  ],
  applied: [],
  sort: "recent",
};

function show(lookup: StudioPageLookup): void {
  function Page(): ReturnType<typeof StudioRoute> {
    return <StudioRoute lookup={lookup} />;
  }
  renderRoutes({ "/demo": Page }, "/demo");
}

function renderStudio(studio: Partial<PublicStudio>, posts: PublicPostList): void {
  show({ found: true, studio: { ...STUDIO, ...studio }, posts });
}

const LOGO: PublicImage = {
  width: 320,
  height: 320,
  alt: "Tinta, o logótipo",
  sources: [{ box: 320, width: 320, height: 320, url: "/api/public/media/demo/logo/320.jpg" }],
};

/** A cold lazy import can take longer than `findBy`'s default second on a busy machine. */
const LAZY_MS = 4000;

describe(StudioRoute, () => {
  beforeEach(() => {
    // The footer asks who the visitor is; unlisted, the API answers 404 and they are unknown.
    stubApi({});
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    restoreHostZone();
  });

  it("offers a visitor who shares their views the way out, in the footer, with no posts too", async () => {
    expect.assertions(1);

    stubApi({ "GET /public/studios/demo/visitor": json(200, { known: true, firstName: "Ana", consent: "granted" }) });
    renderStudio({}, NO_POSTS);

    await expect(
      screen.findByRole("button", { name: m.visitor_withdraw() }, { timeout: LAZY_MS }),
    ).resolves.toBeDefined();
  });

  it("leads with the cover, loaded first and not lazily", async () => {
    expect.hasAssertions();

    renderStudio({ profile: { bio: "", links: [], cover: COVER } }, ONE_POST);
    await screen.findByRole("img", { name: "Rosa no antebraço" });
    const [first] = document.querySelectorAll("img");

    expect(first?.getAttribute("src")).toBe("/api/public/media/demo/cover/1600.jpg");
    expect(first?.getAttribute("fetchpriority")).toBe("high");
    expect(first?.getAttribute("loading")).not.toBe("lazy");
    expect(first?.getAttribute("srcset")).toBe(
      "/api/public/media/demo/cover/400.jpg 400w, /api/public/media/demo/cover/1600.jpg 1600w",
    );
  });

  it("shows the logo by the name, with the alt text the API gives it", async () => {
    expect.hasAssertions();

    renderStudio({ profile: { bio: "", links: [], cover: COVER, logo: LOGO } }, NO_POSTS);
    const logo = await screen.findByRole("img", { name: "Tinta, o logótipo" });

    expect(logo.getAttribute("src")).toBe("/api/public/media/demo/logo/320.jpg");
    expect(logo.getAttribute("loading")).not.toBe("lazy");
  });

  it("shows the name alone, with no image, when there is no cover", async () => {
    expect.hasAssertions();

    renderStudio({}, NO_POSTS);
    const heading = await screen.findByRole("heading", { level: 1 });

    expect(heading.textContent).toBe("Estúdio Tinta Demo");
    expect(document.querySelectorAll("img")).toHaveLength(0);
  });

  it("says how it works while there is nothing to show", async () => {
    expect.hasAssertions();

    renderStudio({}, NO_POSTS);
    const steps = await screen.findByRole("list", { name: m.studio_how_title() }, { timeout: LAZY_MS });

    expect(steps.querySelectorAll("li")).toHaveLength(3);
  });

  it("leaves the steps out once there is work on the page", async () => {
    expect.hasAssertions();

    renderStudio({ profile: { bio: "", links: [], cover: COVER } }, ONE_POST);
    await screen.findByRole("img", { name: "Rosa no antebraço" });

    expect(screen.queryByRole("heading", { name: m.studio_how_title() })).toBeNull();
  });

  it("keeps the bio's line breaks", async () => {
    expect.hasAssertions();

    renderStudio({ profile: { bio: "Tatuagem fina.\nSó por marcação.", links: [] } }, NO_POSTS);
    const bio = await screen.findByText(/Tatuagem fina/u);

    expect(bio.textContent).toBe("Tatuagem fina.\nSó por marcação.");
    expect(bio.classList.contains("whitespace-pre-line")).toBe(true);
  });

  it("leads to the quote form, and prints each link the way people know it", async () => {
    expect.hasAssertions();

    renderStudio(
      {
        profile: {
          bio: "",
          links: [
            { kind: "instagram", value: "tinta.demo" },
            { kind: "tiktok", value: "tinta.tt" },
            { kind: "website", value: "https://www.tinta.example/sobre" },
            { kind: "email", value: "ola@tinta.example" },
          ],
        },
      },
      NO_POSTS,
    );
    // The hero's: the header and the footer have some of them too.
    const links = await within(await screen.findByRole("main")).findAllByRole("link");

    expect(links.map((link) => [link.textContent, link.getAttribute("href")])).toStrictEqual([
      [m.intake_ask(), "/demo/intake"],
      ["Instagram @tinta.demo", "https://www.instagram.com/tinta.demo"],
      ["TikTok @tinta.tt", "https://www.tiktok.com/@tinta.tt"],
      ["www.tinta.example", "https://www.tinta.example/sobre"],
      ["ola@tinta.example", "mailto:ola@tinta.example"],
    ]);
  });

  it("announces guest spots on their calendar days, with no time zone shift", async () => {
    expect.hasAssertions();

    // West of UTC, midnight UTC on the 12th is still the 11th: a date read in the visitor's zone would slip.
    setHostZone("America/Los_Angeles");
    renderStudio(
      { guestSpots: [{ artistId: "a1", name: "Rita Ink", startsOn: "2027-01-12", endsOn: "2027-01-20" }] },
      NO_POSTS,
    );
    // Read as it is: formatRange puts thin spaces around the dash, which a text query would collapse.
    const spots = await screen.findByRole("list", { name: m.studio_guest_spots_label() });
    const format = new Intl.DateTimeFormat(getLocale(), { day: "numeric", month: "long", timeZone: "UTC" });
    const dates = format.formatRange(new Date("2027-01-12T00:00:00Z"), new Date("2027-01-20T00:00:00Z"));

    expect(spots.textContent.startsWith(`${dates}${m.studio_guest_name({ name: "Rita Ink" })}`)).toBe(true);
    expect(dates).toMatch(/12.*20/u);
  });

  it("has no gallery at all when the studio has published nothing", async () => {
    expect.hasAssertions();

    renderStudio({}, NO_POSTS);
    await screen.findByRole("heading", { level: 1 });

    expect(screen.queryByRole("heading", { name: m.studio_gallery_title() })).toBeNull();
  });

  it("shows the gallery when there are posts", async () => {
    expect.hasAssertions();

    renderStudio({}, ONE_POST);

    await expect(screen.findByRole("heading", { name: m.studio_gallery_title() })).resolves.toBeDefined();
    await expect(screen.findByRole("link", { name: "Rosa no antebraço" })).resolves.toBeDefined();
  });
});
