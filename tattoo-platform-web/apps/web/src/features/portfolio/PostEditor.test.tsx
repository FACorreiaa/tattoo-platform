import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { CATALOGUE, FINE, HEALED, PHOTO_GROUP, TRIBAL } from "@/features/styles/stylesFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { json, stubApi } from "@/testing/stubApi.ts";

import { FIRST, GROUPS, image, PATCH, post, renderEditor, save, SECOND, typeSelect } from "./editorHarness.tsx";

const OLD_TYPE = { ...HEALED, id: "60000000-0000-4000-8000-000000000008", name: "Antiga", archived: true };
const WITH_OLD_TYPE = {
  ...CATALOGUE,
  items: [...CATALOGUE.items.slice(0, 2), { ...PHOTO_GROUP, values: [HEALED, OLD_TYPE] }],
};

/** What image `number`'s Tipo select offers. */
function labels(number: number): (string | null)[] {
  return Array.from(typeSelect(number).options, (option) => option.textContent);
}

describe("postEditor tags and Tipo", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("sends the Tipo chosen for image 2 with that image", async () => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: json(200, CATALOGUE), [PATCH]: json(200, post([])) });
    renderEditor(post([]));
    await screen.findByRole("combobox", { name: m.post_image_type_label({ number: 2 }) });
    fireEvent.change(typeSelect(2), { target: { value: HEALED.id } });

    await expect(save(seen)).resolves.toMatchObject({
      media: [{ mediaId: FIRST }, { mediaId: SECOND, photoStyleId: HEALED.id }],
    });
  });

  it("keeps an image's Tipo when the image moves", async () => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: json(200, CATALOGUE), [PATCH]: json(200, post([])) });
    renderEditor(post([]));
    await screen.findByRole("combobox", { name: m.post_image_type_label({ number: 2 }) });
    fireEvent.change(typeSelect(2), { target: { value: HEALED.id } });
    fireEvent.click(screen.getByRole("button", { name: m.post_image_earlier_named({ number: 2 }) }));

    expect(typeSelect(1).value).toBe(HEALED.id);
    expect(typeSelect(2).value).toBe("");
    await expect(save(seen)).resolves.toMatchObject({
      media: [{ mediaId: SECOND, photoStyleId: HEALED.id }, { mediaId: FIRST }],
    });
  });

  it("offers an archived Tipo only to the photo that has it, labelled", async () => {
    expect.hasAssertions();

    stubApi({ [GROUPS]: json(200, WITH_OLD_TYPE) });
    renderEditor(post([], [image(FIRST, OLD_TYPE.id), image(SECOND)]));
    await screen.findByRole("combobox", { name: m.post_image_type_label({ number: 1 }) });

    expect(typeSelect(1).value).toBe(OLD_TYPE.id);
    expect(labels(1)).toStrictEqual([
      m.post_image_type_none(),
      HEALED.name,
      m.post_tags_archived({ name: OLD_TYPE.name }),
    ]);
    expect(labels(2)).toStrictEqual([m.post_image_type_none(), HEALED.name]);
  });

  it("offers no Tipo when the studio has no photo group", async () => {
    expect.hasAssertions();

    stubApi({ [GROUPS]: json(200, { ...CATALOGUE, items: CATALOGUE.items.slice(0, 2) }) });
    renderEditor(post([]));
    await screen.findByRole("button", { name: FINE.name });

    expect(screen.queryByRole("combobox")).toBeNull();
  });

  it("keeps each image's Tipo, and leaves the tags alone, when the groups fail to load", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      [GROUPS]: json(500, { code: "internal", message: "x" }),
      [PATCH]: json(200, post([])),
    });
    renderEditor(post([FINE.id], [image(FIRST, HEALED.id), image(SECOND, OLD_TYPE.id)]));
    // A server failure is tried once more, a second later, before it counts.
    await screen.findByText(m.post_styles_failed(), undefined, { timeout: 3000 });
    const body = await save(seen);

    expect(body).toMatchObject({ media: [{ photoStyleId: HEALED.id }, { photoStyleId: OLD_TYPE.id }] });
    expect(body).not.toHaveProperty("styleIds");
  });

  it("sends an archived tag the post has until it is removed", async () => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: json(200, CATALOGUE), [PATCH]: json(200, post([])) });
    renderEditor(post([TRIBAL.id]));
    fireEvent.click(await screen.findByRole("button", { name: FINE.name }));

    await expect(save(seen)).resolves.toMatchObject({ styleIds: [TRIBAL.id, FINE.id] });
  });

  // The last number is how often the groups are read: twice when the refusal means they are out of date.
  it.each([
    ["too_many_tags", () => m.post_error_too_many_tags(), 1],
    ["invalid_style", () => m.post_error_style(), 2],
    ["invalid_photo_style", () => m.post_error_photo_style(), 2],
  ])("says what a 422 %s means under its field", async (code, text, reads) => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: json(200, CATALOGUE), [PATCH]: json(422, { code, message: "x" }) });
    renderEditor(post([FINE.id]));
    await screen.findByRole("button", { name: FINE.name });
    await save(seen);

    await expect(screen.findByText(text())).resolves.toBeDefined();

    await waitFor(() => {
      expect(seen.filter((request) => request.key === GROUPS)).toHaveLength(reads);
    });
  });
});
