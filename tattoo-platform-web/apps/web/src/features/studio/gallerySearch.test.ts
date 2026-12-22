import { describe, expect, it } from "vite-plus/test";

import { validateGallerySearch } from "./gallerySearch.ts";

/** The test's tag id number `index`. */
function uuid(index: number): string {
  return `00000000-0000-4000-8000-${String(index).padStart(12, "0")}`;
}

describe(validateGallerySearch, () => {
  it("takes a single tag as a list of one, and keeps the sort", () => {
    expect.hasAssertions();

    expect(validateGallerySearch({ tag: uuid(1), sort: "recent" })).toStrictEqual({ tag: [uuid(1)], sort: "recent" });
  });

  it("drops duplicates and what is not an id, and keeps at most 20", () => {
    expect.hasAssertions();

    const many = Array.from({ length: 25 }, (_unused, index) => uuid(index));

    expect(validateGallerySearch({ tag: ["x", uuid(0), ...many] }).tag).toStrictEqual(many.slice(0, 20));
  });

  // The router JSON-parses what it can, so anything can arrive from a link. An absent key would leave the
  // raw value in the route's search: both keys are always answered.
  it("answers both keys as undefined for anything it cannot use", () => {
    expect.hasAssertions();

    for (const raw of [
      {},
      { tag: "x", sort: "popular" },
      { tag: 12, sort: true },
      { tag: [[uuid(1)], { nested: 1 }, 7] },
    ]) {
      expect(validateGallerySearch(raw)).toStrictEqual({ tag: undefined, sort: undefined });
    }
  });

  // The API answers ids in lower case, and the gallery compares the URL's with them.
  it("writes ids in lower case", () => {
    expect.hasAssertions();

    const sent = ["0000000A-0000-4000-8000-00000000000B", "0000000a-0000-4000-8000-00000000000b"];

    expect(validateGallerySearch({ tag: sent }).tag).toStrictEqual(["0000000a-0000-4000-8000-00000000000b"]);
  });
});
