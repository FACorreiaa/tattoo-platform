import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { CATALOGUE, HEALED } from "@/features/styles/stylesFixtures.ts";
import { m } from "@/paraglide/messages.js";
import { json, stubApi } from "@/testing/stubApi.ts";

import { FIRST, GROUPS, image, PATCH, post, renderEditor, save, SECOND, typeSelect } from "./editorHarness.tsx";

const ADDED = "0a1b2c3d-0000-4000-8000-000000000003";
const MEDIA = { id: ADDED, kind: "post", state: "ready", width: 800, height: 600, sources: [] };

/** A PUT to the blob store that succeeds at once. */
class StoredUpload extends EventTarget {
  public readonly upload = new EventTarget();
  public readonly status = 200;
  public readonly open = vi.fn<() => void>();
  public readonly setRequestHeader = vi.fn<() => void>();
  public readonly abort = vi.fn<() => void>();
  public readonly send = vi.fn<() => void>(() => {
    queueMicrotask(() => {
      this.dispatchEvent(new Event("load"));
    });
  });
}

describe("postEditor Tipos as images come and go", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("keeps the others' Tipos when an image is added, and gives the new one its own", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      [GROUPS]: json(200, CATALOGUE),
      [PATCH]: json(200, post([])),
      "POST /media/uploads": json(201, {
        mediaId: ADDED,
        uploadUrl: "https://blobs.test/put/abc",
        uploadHeaders: {},
        expiresAt: "2026-12-17T12:15:00Z",
      }),
      [`POST /media/${ADDED}/complete`]: json(200, MEDIA),
    });
    vi.stubGlobal("XMLHttpRequest", StoredUpload);
    renderEditor(post([], [image(FIRST, HEALED.id), image(SECOND)]));
    await screen.findByRole("combobox", { name: m.post_image_type_label({ number: 1 }) });
    fireEvent.change(screen.getByLabelText(m.post_images_add()), {
      target: { files: [new File([new Uint8Array([255, 216, 255])], "c.jpg", { type: "image/jpeg" })] },
    });
    await waitFor(() => {
      expect(seen.some(({ key }) => key.endsWith("/complete"))).toBe(true);
    });

    expect(typeSelect(3).value).toBe("");

    fireEvent.change(typeSelect(3), { target: { value: HEALED.id } });

    await expect(save(seen)).resolves.toMatchObject({
      media: [
        { mediaId: FIRST, photoStyleId: HEALED.id },
        { mediaId: SECOND },
        { mediaId: ADDED, photoStyleId: HEALED.id },
      ],
    });
  });

  it("keeps each remaining image's Tipo when one is removed", async () => {
    expect.hasAssertions();

    const seen = stubApi({ [GROUPS]: json(200, CATALOGUE), [PATCH]: json(200, post([])) });
    renderEditor(post([], [image(FIRST), image(SECOND, HEALED.id)]));
    await screen.findByRole("combobox", { name: m.post_image_type_label({ number: 1 }) });
    fireEvent.click(screen.getByRole("button", { name: m.post_image_remove_named({ number: 1 }) }));

    expect(typeSelect(1).value).toBe(HEALED.id);
    await expect(save(seen)).resolves.toMatchObject({ media: [{ mediaId: SECOND, photoStyleId: HEALED.id }] });
  });
});
