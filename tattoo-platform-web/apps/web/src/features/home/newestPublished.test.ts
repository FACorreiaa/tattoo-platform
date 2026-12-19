import { describe, expect, it } from "vite-plus/test";

import type { Post } from "@/features/portfolio/portfolioQueries.ts";

import { newestPublished } from "./newestPublished.ts";

function post(id: string, state: Post["state"], publishedAt?: string): Post {
  const base = { id, caption: "", state, artistUserId: "u", media: [], styleIds: [] };
  return publishedAt === undefined ? base : { ...base, publishedAt };
}

describe(newestPublished, () => {
  it("keeps the six newest published posts, newest first, whatever order the list came in", () => {
    expect.assertions(1);

    const posts = [
      post("p1", "published", "2026-12-01T10:00:00Z"),
      post("d1", "draft"),
      post("p7", "published", "2026-12-07T10:00:00Z"),
      post("u1", "unpublished", "2026-12-08T10:00:00Z"),
      post("p3", "published", "2026-12-03T10:00:00.5Z"),
      post("p2", "published", "2026-12-02T10:00:00Z"),
      post("p6", "published", "2026-12-06T10:00:00Z"),
      post("p4", "published", "2026-12-04T10:00:00Z"),
      post("p5", "published", "2026-12-05T10:00:00Z"),
    ];

    expect(newestPublished(posts).map(({ id }) => id)).toStrictEqual(["p7", "p6", "p5", "p4", "p3", "p2"]);
  });

  it("breaks a tie on the publish time by id, descending, as the public gallery does", () => {
    expect.assertions(1);

    const at = "2026-12-01T10:00:00Z";

    expect(newestPublished([post("a", "published", at), post("b", "published", at)]).map(({ id }) => id)).toStrictEqual(
      ["b", "a"],
    );
  });
});
