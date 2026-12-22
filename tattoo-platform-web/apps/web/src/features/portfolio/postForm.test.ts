import { describe, expect, it } from "vite-plus/test";

import { BLACK, CATALOGUE, FINE, HEALED, LOOSE, TRIBAL } from "@/features/styles/stylesFixtures.ts";

import { fieldsOf, tagIdsToSend } from "./postForm.ts";

const UNKNOWN = "a0000000-0000-4000-8000-0000000000ff";

describe(tagIdsToSend, () => {
  it("keeps an archived tag the post had, and drops an unknown one, in the order picked", () => {
    expect.hasAssertions();

    expect(tagIdsToSend([TRIBAL.id, UNKNOWN, FINE.id], CATALOGUE)).toStrictEqual([TRIBAL.id, FINE.id]);
  });

  it("keeps ungrouped values and drops Tipo values, which are a photo's", () => {
    expect.hasAssertions();

    const catalogue = { ...CATALOGUE, ungrouped: [LOOSE] };

    expect(tagIdsToSend([LOOSE.id, HEALED.id, BLACK.id], catalogue)).toStrictEqual([LOOSE.id, BLACK.id]);
  });

  it("says nothing until the groups are known", () => {
    expect.hasAssertions();

    expect(tagIdsToSend([FINE.id], undefined)).toBeUndefined();
  });
});

describe(fieldsOf, () => {
  it("gives each image its Tipo, and leaves the key out of one with none", () => {
    expect.hasAssertions();

    const item = { id: "one", mediaId: "one", state: "ready", progress: 100, sources: [] } as const;
    const items = [item, { ...item, id: "two", mediaId: "two" }];
    const { media } = fieldsOf({ title: "", caption: "", credit: "" }, items, {
      alts: {},
      tipos: { two: HEALED.id, one: "" },
    });

    expect(media).toStrictEqual([
      { mediaId: "one", alt: "" },
      { mediaId: "two", alt: "", photoStyleId: HEALED.id },
    ]);
  });
});
