import { cleanup, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { SeenRequest } from "@/testing/stubApi.ts";
import { empty, json, stubApi } from "@/testing/stubApi.ts";

import { page, summary } from "./intakesFixtures.ts";
import { NewIntakes } from "./NewIntakes.tsx";

function Home(): ReactElement {
  return (
    <>
      <NewIntakes studioSlug="demo" />
      <p>posts</p>
    </>
  );
}

async function openHome(handler: Parameters<typeof stubApi>[0][string]): Promise<SeenRequest[]> {
  const seen = stubApi({ "GET /intakes": handler });
  renderRoutes({ "/app": Home }, "/app");
  await screen.findByText("posts");
  await waitFor(() => {
    if (seen.length === 0) {
      throw new Error("not asked yet");
    }
  });
  return seen;
}

describe(NewIntakes, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows the newest few, and the way to the rest", async () => {
    expect.assertions(3);

    const items = ["Ana", "Bia", "Carla", "Duarte"].map((name) => summary(name));
    const seen = await openHome(json(200, page(items, { new: 4 })));
    await screen.findByRole("heading", { level: 2, name: m.inbox_home_title() });

    expect(screen.getAllByRole("listitem").map((row) => row.textContent?.slice(0, 3))).toStrictEqual([
      "Ana",
      "Bia",
      "Car",
    ]);
    expect(screen.getByRole("link", { name: m.inbox_home_all() }).getAttribute("href")).toBe("/app/intakes");
    expect(seen.map(({ query }) => query)).toStrictEqual(["?status=new"]);
  });

  it.each([
    ["there is nothing new", json(200, page([], { replied: 3 }))],
    ["the request fails", empty(500)],
  ])("shows nothing when %s", async (_when, handler) => {
    expect.assertions(1);

    await openHome(handler);

    expect(screen.queryByRole("heading")).toBeNull();
  });
});
