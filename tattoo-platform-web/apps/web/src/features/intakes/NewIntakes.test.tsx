import { cleanup, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { asMember } from "@/testing/session.tsx";
import type { SeenRequest } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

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
  renderRoutes({ "/app": asMember("owner", Home) }, "/app");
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

  it("says in one line that there is nothing new, with the way to the rest", async () => {
    expect.assertions(3);

    await openHome(json(200, page([], { replied: 3 })));

    await expect(screen.findByText(m.home_intakes_none())).resolves.toBeDefined();
    expect(screen.getByRole("link", { name: m.inbox_home_all() })).toBeDefined();
    expect(screen.queryByRole("listitem")).toBeNull();
  });

  it("says that they could not be read, and not that there are none", async () => {
    expect.assertions(2);

    await openHome(json(422, { code: "x", message: "x" }));

    await expect(screen.findByText(m.inbox_failed())).resolves.toBeDefined();
    expect(screen.queryByText(m.home_intakes_none())).toBeNull();
  });
});
