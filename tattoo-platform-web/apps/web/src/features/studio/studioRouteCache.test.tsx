import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { pause } from "@/testing/stubApi.ts";
import type { SeenRequest } from "@/testing/stubApi.ts";

import { forgetVisit } from "./loadStudio.ts";
import {
  BOTH,
  chip,
  FINE,
  filterButton,
  hold,
  LAZY,
  release,
  server,
  startServer,
  visit,
} from "./studioRouteHarness.tsx";

// The studio route on addresses the router has already loaded: what it may show again, and what it may not.

vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon: vi.fn<() => void>() }));

/** Past a minute, and within the five an answer is kept for the way back from a post. */
const BROWSED_MS = 121_000;
/** Past those five minutes. */
const OLD_MS = 301_000;
const SETTLE_MS = 50;

function later(ms: number): void {
  vi.spyOn(Date, "now").mockReturnValue(Date.now() + ms);
}

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
}

function button(name: string): HTMLElement {
  return screen.getByRole("button", { name });
}

function busy(element: HTMLElement): string | null {
  return element.getAttribute("aria-busy");
}

/** The requests sent since `from`, but for the visitor footer's and the offer's: they ask each time they show. */
function asked(seen: SeenRequest[], from: number): string[] {
  return seen
    .slice(from)
    .map(({ key }) => key)
    .filter((key) => !key.endsWith("/visitor") && !key.endsWith("/booking"));
}

function retry(): HTMLElement {
  return button(m.common_retry());
}

function more(): HTMLElement {
  return button(m.studio_gallery_more());
}

async function shows(name: string): Promise<void> {
  await screen.findByRole("img", { name }, LAZY);
}

/** A step through the history, and whatever it starts. */
async function move(step: () => void): Promise<void> {
  act(step);
  await settle();
}

/** Back from here, with the page it leads to on screen. */
async function openPost(name: string): Promise<void> {
  fireEvent.click(screen.getByRole("img", { name }));
  await screen.findByRole("link", { name: /Estúdio Tinta Demo/u }, LAZY);
  await settle();
}

describe("the studio route, on an address already loaded", () => {
  const api: { seen: SeenRequest[] } = { seen: [] };

  beforeEach(() => {
    api.seen = startServer();
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    forgetVisit();
  });

  it("holds a retry: all three pending, and a second press sends nothing", async () => {
    expect.hasAssertions();

    await visit(BOTH);
    server.postsDown = true;
    fireEvent.click(chip(FINE.name));
    await screen.findByRole("alert", undefined, LAZY);
    server.postsDown = false;
    hold();
    fireEvent.click(retry());
    await settle();

    expect(busy(retry())).toBe("true");
    expect(busy(filterButton())).toBe("true");
    expect(busy(more())).toBe("true");

    const before = api.seen.length;
    fireEvent.click(retry());
    await settle();

    expect(api.seen).toHaveLength(before);

    await release();
    await waitFor(() => {
      expect(screen.queryByRole("alert")).toBeNull();
    });
  });

  it("is pending on 'Limpar' to an address loaded a moment ago", async () => {
    expect.hasAssertions();

    const history = await visit("/demo");
    act(() => {
      history.push(BOTH);
    });
    await shows("Trabalho p2");
    hold();
    fireEvent.click(button(m.studio_gallery_clear()));
    await settle();

    expect(busy(filterButton())).toBe("true");
    expect(busy(more())).toBe("true");

    await release();
    await shows("Trabalho p0");

    expect(busy(filterButton())).toBeNull();
  });

  it("loads a failed address again, pending, without the old message", async () => {
    expect.hasAssertions();

    const history = await visit(BOTH);
    server.postsDown = true;
    fireEvent.click(button(m.studio_gallery_clear()));
    await screen.findByRole("alert", undefined, LAZY);
    server.postsDown = false;
    act(() => {
      history.back();
    });
    await waitFor(() => {
      expect(screen.queryByRole("alert")).toBeNull();
    });
    hold();
    fireEvent.click(button(m.studio_gallery_clear()));
    await settle();

    expect(screen.queryByRole("alert")).toBeNull();
    expect(busy(filterButton())).toBe("true");

    await release();
    await shows("Trabalho p0");
  });

  // Its answer is thrown away with the navigation that replaces it: the router still holds the failure.
  it("asks again on Back when an earlier try was left before it answered", async () => {
    expect.hasAssertions();

    const history = await visit(BOTH);
    server.postsDown = true;
    fireEvent.click(chip(FINE.name));
    await screen.findByRole("alert", undefined, LAZY);
    server.postsDown = false;
    await openPost("Trabalho p2");
    hold();
    await move(() => {
      history.back();
    });
    await move(() => {
      history.forward();
    });
    await release();
    hold();
    await move(() => {
      history.back();
    });

    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.queryByRole("button", { name: m.studio_gallery_more() })).toBeNull();

    await release();
    await shows("Trabalho p1");
  });

  it("asks again when the visitor comes from anywhere else, and shows what was published since", async () => {
    expect.hasAssertions();

    const history = await visit("/demo");
    act(() => {
      history.push("/login");
    });
    await screen.findByRole("heading", { name: m.login_title() }, LAZY);
    server.published = true;
    const before = api.seen.length;
    act(() => {
      history.push("/demo");
    });
    await shows("Trabalho novo");

    expect(asked(api.seen, before)).toContain("GET /public/studios/demo/posts");
  });

  it("shows the gallery at once on the way back from a post, asking for nothing", async () => {
    expect.hasAssertions();

    const history = await visit("/demo");
    await openPost("Trabalho p0");
    later(BROWSED_MS);
    const before = api.seen.length;
    // The link's intent preload must not ask either.
    fireEvent.focus(screen.getByRole("link", { name: /Estúdio Tinta Demo/u }));
    await settle();
    act(() => {
      history.back();
    });
    await shows("Trabalho p0");
    await settle();

    expect(asked(api.seen, before)).toStrictEqual([]);
  });

  it("asks again on the way back from a post once the answer is old", async () => {
    expect.hasAssertions();

    const history = await visit("/demo");
    await openPost("Trabalho p0");
    later(OLD_MS);
    const before = api.seen.length;
    hold();
    act(() => {
      history.back();
    });
    await settle();

    expect(asked(api.seen, before)).toContain("GET /public/studios/demo/posts");
    // Until it answers, the post stays on screen.
    expect(screen.queryByRole("button", { name: m.studio_gallery_more() })).toBeNull();

    await release();
    await shows("Trabalho p0");

    expect(more()).toBeDefined();
  });
});
