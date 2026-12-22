import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { gated, json, stubApi } from "@/testing/stubApi.ts";

import type { PublicPost, PublicStudio } from "./loadStudio.ts";
import { loadPostPage, loadStudioPage } from "./loadStudio.ts";

const STUDIO: PublicStudio = {
  slug: "demo",
  name: "Estúdio Tinta Demo",
  defaultLocale: "pt-PT",
  profile: { bio: "", links: [] },
  guestSpots: [],
};

const POST: PublicPost = {
  id: "p1",
  caption: "",
  publishedAt: "2026-12-01T10:00:00Z",
  images: [],
  styles: [],
  cover: 0,
};
const NOT_FOUND = { code: "studio_not_found", message: "no" };

describe(loadStudioPage, () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("asks for the studio and its first posts at the same time", async () => {
    expect.hasAssertions();

    const studio = gated(json(200, STUDIO));
    const posts = gated(json(200, { items: [POST], nextCursor: "c1" }));
    const seen = stubApi({
      "GET /public/studios/demo": studio.handler,
      "GET /public/studios/demo/posts": posts.handler,
    });

    const loading = loadStudioPage("demo");
    await vi.waitFor(() => {
      expect(seen.map((request) => request.key)).toHaveLength(2);
    });
    studio.open();
    posts.open();

    await expect(loading).resolves.toStrictEqual({
      found: true,
      studio: STUDIO,
      posts: { items: [POST], nextCursor: "c1" },
    });
  });

  it("asks for the posts of the tags and the sort in the URL", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      "GET /public/studios/demo": json(200, STUDIO),
      "GET /public/studios/demo/posts": json(200, { items: [] }),
    });

    await loadStudioPage("demo", { tag: ["a", "b"], sort: "recent" });

    expect(seen.map((request) => request.query)).toContain("?tag=a&tag=b&sort=recent");
  });

  // The router keeps what the route's validator leaves out, so a link's other keys arrive here too.
  it("sends nothing else a link carries, so a stray cursor cannot break the page", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      "GET /public/studios/demo": json(200, STUDIO),
      "GET /public/studios/demo/posts": json(200, { items: [] }),
    });
    const linked = { tag: ["a"], cursor: "x" };

    await loadStudioPage("demo", linked);

    expect(seen.map((request) => request.query)).toContain("?tag=a");
  });

  it("keeps the studio when a filtered page of posts fails, so the gallery can say so", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/demo": json(200, STUDIO),
      "GET /public/studios/demo/posts": json(500, { code: "internal", message: "x" }),
    });

    await expect(loadStudioPage("demo", { tag: ["a"] })).resolves.toStrictEqual({
      found: true,
      studio: STUDIO,
      posts: undefined,
    });
  });

  it("answers not found for an unknown slug", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/nada": json(404, NOT_FOUND),
      "GET /public/studios/nada/posts": json(404, NOT_FOUND),
    });

    await expect(loadStudioPage("nada")).resolves.toStrictEqual({ found: false });
  });

  it("throws when the posts cannot be read for a studio that exists", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/demo": json(200, STUDIO),
      "GET /public/studios/demo/posts": json(500, { code: "internal", message: "x" }),
    });

    await expect(loadStudioPage("demo")).rejects.toThrow(/500/u);
  });
});

describe(loadPostPage, () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("reads the studio and the post", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/demo": json(200, STUDIO),
      "GET /public/studios/demo/posts/p1": json(200, POST),
    });

    await expect(loadPostPage("demo", "p1")).resolves.toStrictEqual({ found: true, studio: STUDIO, post: POST });
  });

  it("knows the studio when only the post is missing", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/demo": json(200, STUDIO),
      "GET /public/studios/demo/posts/nada": json(404, { code: "post_not_found", message: "no" }),
    });

    await expect(loadPostPage("demo", "nada")).resolves.toStrictEqual({ found: false, studio: STUDIO });
  });

  it("answers not found with no studio for an unknown slug", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/nada": json(404, NOT_FOUND),
      "GET /public/studios/nada/posts/p1": json(404, NOT_FOUND),
    });

    await expect(loadPostPage("nada", "p1")).resolves.toStrictEqual({ found: false });
  });
});
