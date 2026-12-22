import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { CATALOGUE, FINE, HEALED, PHOTO_GROUP, ROMAN, SUBJECT_GROUP } from "@/features/styles/stylesFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { gated, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { FIRST, GROUPS, image, PATCH, post, renderEditor, save, typeSelect } from "./editorHarness.tsx";

// Values are only ever archived, so a saved tag or Tipo the groups do not have means this browser's groups
// are out of date: someone else made the value after they were read.

const [STYLE, , PHOTO] = CATALOGUE.items;
/** Read before "Romano" and "Cicatrizada" existed. */
const STALE = {
  ...CATALOGUE,
  items: [STYLE, { ...SUBJECT_GROUP, values: [] }, { ...PHOTO, values: [] }],
};
const FRESH = { ...CATALOGUE, items: [STYLE, SUBJECT_GROUP, PHOTO_GROUP] };
const SERVER_ERROR = json(500, { code: "internal", message: "x" });
/** A server failure is tried once more, a second later, before it counts. */
const AFTER_RETRY = { timeout: 3000 };

function tagged(): ReturnType<typeof post> {
  return post([ROMAN.id, FINE.id], [image(FIRST, HEALED.id)]);
}

function reads(seen: ReturnType<typeof stubApi>): number {
  return seen.filter(({ key }) => key === GROUPS).length;
}

describe("postEditor with out-of-date groups", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("reads the groups again, then shows the tag and keeps it in the save", async () => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: onceThen(json(200, STALE), json(200, FRESH)), [PATCH]: json(200, tagged()) });
    renderEditor(tagged());
    const roman = await screen.findByRole("button", { name: ROMAN.name });

    expect(roman.getAttribute("aria-pressed")).toBe("true");
    expect(typeSelect(1).value).toBe(HEALED.id);
    expect(reads(seen)).toBe(2);
    await expect(save(seen)).resolves.toMatchObject({
      styleIds: [ROMAN.id, FINE.id],
      media: [{ photoStyleId: HEALED.id }],
    });
  });

  it("keeps the untouched tag when another is toggled after the second read", async () => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: onceThen(json(200, STALE), json(200, FRESH)), [PATCH]: json(200, tagged()) });
    renderEditor(tagged());
    await screen.findByRole("button", { name: ROMAN.name });
    fireEvent.click(screen.getByRole("button", { name: FINE.name }));

    await expect(save(seen)).resolves.toMatchObject({ styleIds: [ROMAN.id] });
  });

  it("offers no picker and no Tipo while the second read is on its way, and sends the saved ones", async () => {
    expect.hasAssertions();

    const again = gated(json(200, FRESH));
    const seen = stubApi({ [GROUPS]: onceThen(json(200, STALE), again.handler), [PATCH]: json(200, tagged()) });
    renderEditor(tagged());
    await waitFor(() => {
      expect(reads(seen)).toBe(2);
    });
    const body = await save(seen);

    expect(screen.queryByRole("toolbar")).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.queryByText(m.post_styles_failed())).toBeNull();
    expect(body).not.toHaveProperty("styleIds");
    expect(body).toMatchObject({ media: [{ photoStyleId: HEALED.id }] });

    again.open();
  });

  it.each([
    ["fails", SERVER_ERROR],
    ["still lacks the value", json(200, STALE)],
  ])("says so and sends no tags when the second read %s, without reading on and on", async (_name, second) => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: onceThen(json(200, STALE), second), [PATCH]: json(200, tagged()) });
    renderEditor(tagged());

    await expect(screen.findByText(m.post_styles_failed(), undefined, AFTER_RETRY)).resolves.toBeDefined();

    const read = reads(seen);
    await pause(100);
    const body = await save(seen);

    expect(reads(seen)).toBe(read);
    expect([...screen.queryAllByRole("toolbar"), ...screen.queryAllByRole("combobox")]).toStrictEqual([]);
    expect(body).not.toHaveProperty("styleIds");
    expect(body).toMatchObject({ media: [{ photoStyleId: HEALED.id }] });
  });
});
