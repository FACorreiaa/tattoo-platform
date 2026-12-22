import type { PublicPost, PublicPostList } from "./loadStudio.ts";

/** What a page says about the filter when none is set. */
const UNFILTERED: Pick<PublicPostList, "applied" | "sort"> = { applied: [], sort: "recent" };

/** A published post of two images, named by `id` in their alt text. */
function post(id: string, overrides: Partial<PublicPost> = {}): PublicPost {
  return {
    id,
    caption: "",
    publishedAt: "2026-12-01T10:00:00Z",
    styles: [],
    cover: 0,
    images: [
      {
        width: 1200,
        height: 1800,
        alt: `Trabalho ${id}`,
        sources: [
          { box: 400, width: 267, height: 400, url: `/api/public/media/demo/${id}/400.jpg` },
          { box: 800, width: 533, height: 800, url: `/api/public/media/demo/${id}/800.jpg` },
          { box: 1600, width: 1067, height: 1600, url: `/api/public/media/demo/${id}/1600.jpg` },
        ],
      },
      {
        width: 800,
        height: 600,
        alt: `Segunda ${id}`,
        sources: [{ box: 400, width: 400, height: 300, url: `/api/public/media/demo/${id}-2/400.jpg` }],
      },
    ],
    ...overrides,
  };
}

export { post, UNFILTERED };
