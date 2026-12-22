import { defaultStringifySearch } from "@tanstack/react-router";
import { describe, expect, it } from "vite-plus/test";

import { stringifySearch } from "./searchParams.ts";

describe(stringifySearch, () => {
  it("repeats the key for each item of a list of strings, keeping the keys' order", () => {
    expect.hasAssertions();

    expect(stringifySearch({ tag: ["a", "b"], sort: "recent" })).toBe("?tag=a&tag=b&sort=recent");
  });

  it("writes everything else as the router does", () => {
    expect.hasAssertions();

    for (const search of [
      { name: "ana" },
      { name: "123" },
      { page: 2 },
      { filter: { min: 1 } },
      { mixed: [1, "ana"] },
    ]) {
      expect(stringifySearch(search)).toBe(defaultStringifySearch(search));
    }
  });

  it("writes nothing for an empty list or an absent value", () => {
    expect.hasAssertions();

    expect(stringifySearch({ tag: [], sort: undefined })).toBe("");
    expect(stringifySearch({})).toBe("");
  });
});
