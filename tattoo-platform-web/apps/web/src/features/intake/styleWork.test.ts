import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { post } from "@/features/studio/galleryFixtures.ts";
import type { Handler } from "@/testing/stubApi.ts";
import { json, offline, stubApi } from "@/testing/stubApi.ts";

import { fetchStyleWork } from "./styleWork.ts";

const POSTS = "GET /public/studios/demo/posts";
const FINELINE = "7d1c1f6e-0000-4000-8000-000000000001";

/** A page of two posts, and the tags it says it was filtered by. */
function listed(...tags: string[]): Handler {
  const applied = tags.map((id) => ({ id, name: "Fineline" }));
  return json(200, { items: [post("a"), post("b")], applied, sort: "recent" });
}

describe(fetchStyleWork, () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("asks for six posts of the style, by the contract's filter", async () => {
    expect.assertions(2);

    const seen = stubApi({ [POSTS]: listed(FINELINE) });
    const work = await fetchStyleWork("demo", FINELINE);

    expect(work?.posts.map(({ id }) => id)).toStrictEqual(["a", "b"]);
    expect(seen.map(({ key, query }) => `${key}${query}`)).toStrictEqual([`${POSTS}?tag=${FINELINE}&limit=6`]);
  });

  it("has no work to show when the studio's list was not filtered by the style", async () => {
    expect.assertions(1);

    stubApi({ [POSTS]: listed() });

    await expect(fetchStyleWork("demo", FINELINE)).resolves.toStrictEqual({ posts: [] });
  });

  it.each<[string, Handler]>([
    ["refused", json(500, { code: "internal", message: "x" })],
    ["never answered", offline],
  ])("cannot tell when the request is %s", async (_name, handler) => {
    expect.assertions(1);

    stubApi({ [POSTS]: handler });

    await expect(fetchStyleWork("demo", FINELINE)).resolves.toBeNull();
  });
});
