import type { RouterHistory } from "@tanstack/react-router";
import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { queryClient } from "@/features/session/queryClient.ts";
import { setActiveTenantId } from "@/lib/api.ts";
import { m } from "@/paraglide/messages.js";
import { pause } from "@/testing/stubApi.ts";
import type { SeenRequest } from "@/testing/stubApi.ts";

import { forgetVisit } from "./loadStudio.ts";
import { hold, LAZY, open, release, server, startServer, visit } from "./studioRouteHarness.tsx";

// The studio route after a visit to the console, where the owner may have changed what the gallery shows.

vi.mock(import("@/features/visitor/beacon.ts"), () => ({ beacon: vi.fn<() => void>() }));

const GALLERY = "GET /public/studios/demo/posts";
const SETTLE_MS = 50;

async function settle(): Promise<void> {
  await act(async () => {
    await pause(SETTLE_MS);
  });
}

/** Goes to the console home and returns its link to the studio's page. */
async function openConsole(history: RouterHistory): Promise<HTMLElement> {
  if (history.location.pathname !== "/app") {
    act(() => {
      history.push("/app");
    });
  }
  const link = await screen.findByRole("link", { name: m.profile_view_page() }, LAZY);
  await settle();
  return link;
}

/** Leaves for the public page of a post, as "Ver na página" does after publishing; returns its link back. */
async function openPost(history: RouterHistory): Promise<HTMLElement> {
  act(() => {
    history.push("/demo/p/p0");
  });
  const link = await screen.findByRole("link", { name: /Voltar a|Back to|Volver a/u }, LAZY);
  await settle();
  return link;
}

async function showsNewPost(): Promise<void> {
  await expect(screen.findByRole("img", { name: "Trabalho novo" }, LAZY)).resolves.toBeDefined();
}

describe("the studio route, after a visit to the console", () => {
  const api: { seen: SeenRequest[] } = { seen: [] };
  /** How many times the gallery's posts were asked for. */
  function asked(): number {
    return api.seen.filter(({ key }) => key === GALLERY).length;
  }

  beforeEach(() => {
    api.seen = startServer();
  });

  afterEach(() => {
    cleanup();
    queryClient.clear();
    setActiveTenantId(undefined);
    vi.unstubAllGlobals();
    forgetVisit();
  });

  it("asks again on a post's link back, and shows what was published", async () => {
    expect.hasAssertions();

    const history = await visit("/demo");
    await openConsole(history);
    server.published = true;
    const back = await openPost(history);
    const before = asked();
    fireEvent.click(back);
    await showsNewPost();

    expect(asked()).toBe(before + 1);
  });

  it("asks again when the gallery was preloaded inside the console", async () => {
    expect.hasAssertions();

    const history = open("/app");
    const link = await openConsole(history);
    fireEvent.focus(link);
    await settle();

    expect(asked()).toBe(1);

    server.published = true;
    fireEvent.click(await openPost(history));
    await showsNewPost();

    expect(asked()).toBe(2);
  });

  // The console is still on screen, and its links still work, until the post has loaded.
  it("asks again when the gallery was preloaded while the console was being left", async () => {
    expect.hasAssertions();

    const history = open("/app");
    const link = await openConsole(history);
    hold();
    act(() => {
      history.push("/demo/p/p0");
    });
    await settle();
    fireEvent.focus(link);
    await settle();

    expect(asked()).toBe(1);

    await release();
    const back = await screen.findByRole("link", { name: /Voltar a|Back to|Volver a/u }, LAZY);
    server.published = true;
    fireEvent.click(back);
    await showsNewPost();

    expect(asked()).toBe(2);
  });

  it("opens the gallery from the console without joining a preload still under way", async () => {
    expect.hasAssertions();

    const history = open("/app");
    const link = await openConsole(history);
    hold();
    fireEvent.focus(link);
    await settle();

    expect(asked()).toBe(1);

    fireEvent.click(link);
    await settle();

    expect(asked()).toBe(2);

    server.published = true;
    await release();
    await showsNewPost();

    expect(history.location.pathname).toBe("/demo");
  });
});
