import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { BOOKING, offer } from "@/features/booking/bookingHarness.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { stubApi } from "@/testing/stubApi.ts";

import type { PublicPostList, PublicStudio, StudioPageLookup } from "./loadStudio.ts";
import { StudioRoute } from "./StudioRoute.tsx";

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [{ kind: "instagram", value: "tinta.demo" }] },
  guestSpots: [],
};
const NO_POSTS: PublicPostList = { items: [], applied: [], sort: "recent" };
const ONE_POST: PublicPostList = {
  ...NO_POSTS,
  items: [
    { id: "p1", title: "Rosa", caption: "", publishedAt: "2026-12-01T10:00:00Z", images: [], styles: [], cover: 0 },
  ],
};
/** A cold lazy import can take longer than the default second on a busy machine. */
const LAZY = { timeout: 4000 };

type Tell = (entries: { isIntersecting: boolean }[]) => void;

/** What the page asked to be told about, and how to tell it. */
const watched: { element?: Element; tell?: Tell } = {};

class FakeObserver {
  public readonly observe: (element: Element) => void;
  public readonly disconnect = vi.fn<() => void>();

  public constructor(tell: Tell) {
    this.observe = (element) => {
      watched.element = element;
      watched.tell = tell;
    };
  }
}

/** Says whether the hero's "Pedir orçamento" is on the screen. */
function scrollHero(isIntersecting: boolean): void {
  act(() => {
    watched.tell?.([{ isIntersecting }]);
  });
}

function pageOf(lookup: StudioPageLookup): () => ReturnType<typeof StudioRoute> {
  return function Page() {
    return <StudioRoute lookup={lookup} />;
  };
}

async function open(posts: PublicPostList): Promise<HTMLElement> {
  renderRoutes({ "/demo": pageOf({ found: true, studio: STUDIO, posts }) }, "/demo");
  const header = await screen.findByRole("banner");
  return header;
}

function linkNames(within_: HTMLElement): (string | null)[] {
  return within(within_)
    .getAllByRole("link")
    .map((link) => link.textContent);
}

describe("the header of a studio's page", () => {
  beforeEach(() => {
    vi.stubGlobal("IntersectionObserver", FakeObserver);
    stubApi({});
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("leads to the work and the services, when there are any", async () => {
    expect.hasAssertions();

    stubApi({ [BOOKING]: offer() });
    const header = await open(ONE_POST);

    await waitFor(() => {
      expect(linkNames(header)).toStrictEqual([STUDIO.name, m.studio_gallery_title(), m.offer_title(), m.intake_ask()]);
    }, LAZY);

    expect(within(header).getByRole("link", { name: m.intake_ask() }).getAttribute("href")).toBe("/demo/intake");
  });

  it("names nothing that is not on the page", async () => {
    expect.assertions(2);

    const header = await open(NO_POSTS);
    await screen.findByRole("heading", { name: m.studio_how_title() }, LAZY);

    expect(linkNames(header)).toStrictEqual([STUDIO.name, m.intake_ask()]);
    expect(within(header).queryByRole("navigation")).toBeNull();
  });

  it("moves to a section, and the focus with it, without a new address", async () => {
    expect.assertions(3);

    const scrolled = vi.spyOn(Element.prototype, "scrollIntoView").mockReturnValue();
    const header = await open(ONE_POST);
    const before = globalThis.location.href;
    fireEvent.click(within(header).getByRole("link", { name: m.studio_gallery_title() }));

    expect(document.activeElement?.id).toBe("trabalhos");
    expect(scrolled.mock.contexts).toStrictEqual([document.activeElement]);
    expect(globalThis.location.href).toBe(before);
  });

  it("has the page's one primary button only while the hero's is out of view", async () => {
    expect.assertions(4);

    const header = await open(NO_POSTS);
    const ask = within(header).getByRole("link", { name: m.intake_ask() });

    expect(watched.element?.querySelector("a")?.getAttribute("href")).toBe("/demo/intake");
    expect(ask.classList.contains("bg-primary")).toBe(false);

    scrollHero(false);

    expect(ask.classList.contains("bg-primary")).toBe(true);

    scrollHero(true);

    expect(ask.classList.contains("bg-primary")).toBe(false);
  });
});

describe("the footer of a studio's page", () => {
  beforeEach(() => {
    stubApi({});
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("says whose page it is, how to reach them and where to ask for a quote", async () => {
    expect.assertions(3);

    await open(NO_POSTS);
    const footer = screen.getByRole("contentinfo");
    await within(footer).findByText(STUDIO.name, {}, LAZY);

    expect(linkNames(footer)).toStrictEqual(["Instagram @tinta.demo", m.intake_ask()]);
    expect(within(footer).getByRole("link", { name: m.intake_ask() }).getAttribute("href")).toBe("/demo/intake");
    expect(footer.textContent).toContain(m.locale_switcher_label());
  });
});
