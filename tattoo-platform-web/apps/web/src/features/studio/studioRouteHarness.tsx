import { createMemoryHistory, RouterProvider } from "@tanstack/react-router";
import type { RouterHistory } from "@tanstack/react-router";
import { act, render, screen } from "@testing-library/react";

import { m } from "@/paraglide/messages.js";
import { createAppRouter } from "@/router.tsx";
import { pause, stubApi } from "@/testing/stubApi.ts";
import type { SeenRequest } from "@/testing/stubApi.ts";

import { post } from "./galleryFixtures.ts";
import type { PublicStudio } from "./loadStudio.ts";

// `/{slug}` as the app runs it: the real route, its loader and its gallery, against a stubbed API.

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
};
const FINE = { id: "00000000-0000-4000-8000-00000000000a", name: "Fine line" };
const HEALED = { id: "00000000-0000-4000-8000-00000000000b", name: "Cicatrizada" };
const BOTH = `/demo?tag=${FINE.id}&tag=${HEALED.id}`;
/** A cold lazy import can take longer than `findBy`'s default second on a busy machine. */
const LAZY = { timeout: 4000 };

/** Long enough for the released answers to be rendered. */
const SETTLE_MS = 20;

interface Server {
  studioDown: boolean;
  postsDown: boolean;
  /** Requests for posts waiting to be let through, once `hold` was called. */
  held: (() => void)[] | undefined;
  /** A post published since the page was first asked for. */
  published: boolean;
}

/** What the stubbed API does next: answer, hold the answers back, or fail as with no network. */
const server: Server = { studioDown: false, postsDown: false, held: undefined, published: false };

function answer(down: boolean, body: unknown): Promise<Response> {
  return down ? Promise.reject(new TypeError("Failed to fetch")) : Promise.resolve(Response.json(body));
}

/** A page of posts for the request's tags: each known tag is applied, and every post carries FINE. */
async function posts(request: Request): Promise<Response> {
  if (server.held !== undefined) {
    // oxlint-disable-next-line promise/avoid-new -- held until the test releases it
    await new Promise<void>((resolve) => {
      server.held?.push(resolve);
    });
  }
  const tags = new URL(request.url).searchParams.getAll("tag");
  const applied = [FINE, HEALED].filter(({ id }) => tags.includes(id));
  return answer(server.postsDown, {
    items: [post(`p${applied.length}`, { styles: [FINE] }), ...(server.published ? [post("novo")] : [])],
    applied,
    sort: "recent",
    filterable: true,
    nextCursor: "c1",
  });
}

/** A fresh stubbed API, answering; returns the requests it sees. */
function startServer(): SeenRequest[] {
  Object.assign(server, { studioDown: false, postsDown: false, held: undefined, published: false });
  const values = [FINE, HEALED].map(({ id, name }) => ({ id, name, count: 1 }));
  return stubApi({
    "GET /public/studios/demo": () => answer(server.studioDown, STUDIO),
    "GET /public/studios/demo/posts": posts,
    // The post the unfiltered and the two-tag lists show.
    "GET /public/studios/demo/posts/p0": () => answer(false, post("p0", { styles: [FINE] })),
    "GET /public/studios/demo/tags": () =>
      answer(false, { groups: [{ id: "g", name: "Estilo", target: "post", values }] }),
  });
}

function hold(): void {
  server.held = [];
}

async function release(): Promise<void> {
  const waiting = server.held ?? [];
  server.held = undefined;
  await act(async () => {
    for (const resolve of waiting) {
      resolve();
    }
    await pause(SETTLE_MS);
  });
}

async function visit(at: string): Promise<RouterHistory> {
  const history = createMemoryHistory({ initialEntries: [at] });
  const router = createAppRouter(history);
  render(<RouterProvider router={router} />);
  await screen.findByRole("heading", { level: 1, name: STUDIO.name }, LAZY);
  await screen.findByRole("img", { name: /Trabalho/u }, LAZY);
  return history;
}

function chip(name: string): HTMLElement {
  return screen.getByRole("button", { name: m.studio_gallery_remove_tag({ name }) });
}

function filterButton(): HTMLElement {
  // Read at call time: the language is whatever the visit settled on.
  return screen.getByRole("button", { name: new RegExp(`^${m.studio_gallery_filter()}`, "u") });
}

function sheetDialog(): Promise<HTMLElement> {
  return screen.findByRole("dialog", { name: m.studio_gallery_filter_title() }, LAZY);
}

export { BOTH, chip, FINE, filterButton, HEALED, hold, LAZY, release, server, sheetDialog, startServer, STUDIO, visit };
