import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { json, stubApi } from "@/testing/stubApi.ts";

import { useProfileImages } from "./profileImages.ts";
import type { StudioProfile } from "./profileQueries.ts";

const SAVED_LOGO = "7c1d2e3f-4a5b-4c6d-8e7f-90a1b2c3d4e5";
const PROFILE: StudioProfile = {
  bio: "",
  links: [],
  logo: {
    mediaId: SAVED_LOGO,
    width: 320,
    height: 320,
    sources: [{ box: 320, width: 320, height: 320, url: `/api/media/${SAVED_LOGO}/320.jpg` }],
  },
};
const MIB = 1024 * 1024;

function jpeg(name = "novo.jpg", type = "image/jpeg"): File {
  return new File([new Uint8Array([255, 216, 255])], name, { type });
}

/** The logo's ready image, if the slot still shows one. */
function shownLogo(images: ReturnType<typeof useProfileImages>): string | undefined {
  return images.logo.items.find((item) => item.state === "ready")?.mediaId;
}

describe(useProfileImages, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("keeps the saved logo, shown and saved, when the browser refuses the replacement", () => {
    expect.assertions(4);

    const seen = stubApi({});
    const { result } = renderHook(() => useProfileImages(PROFILE));

    act(() => {
      result.current.logo.add([new File([new Uint8Array(21 * MIB)], "enorme.jpg", { type: "image/jpeg" })]);
    });

    expect(shownLogo(result.current)).toBe(SAVED_LOGO);
    expect(result.current.ids().logoMediaId).toBe(SAVED_LOGO);
    expect(result.current.pending).toBe(false);
    expect(seen).toHaveLength(0);
  });

  it("keeps the saved logo, shown and saved, when the replacement's upload fails", async () => {
    expect.hasAssertions();

    stubApi({ "POST /media/uploads": json(500, { code: "internal", message: "x" }) });
    const { result } = renderHook(() => useProfileImages(PROFILE));

    act(() => {
      result.current.logo.add([jpeg()]);
    });
    await waitFor(() => {
      expect(result.current.logo.items.some((item) => item.state === "failed")).toBe(true);
    });

    expect(shownLogo(result.current)).toBe(SAVED_LOGO);
    expect(result.current.ids().logoMediaId).toBe(SAVED_LOGO);
    expect(result.current.pending).toBe(false);
  });

  it("keeps the saved logo, shown and saved, when uploads are unavailable (503)", async () => {
    expect.hasAssertions();

    stubApi({ "POST /media/uploads": json(503, { code: "uploads_unavailable", message: "x" }) });
    const { result } = renderHook(() => useProfileImages(PROFILE));

    act(() => {
      result.current.logo.add([jpeg()]);
    });
    await waitFor(() => {
      expect(result.current.logo.unavailable).toBe(true);
    });

    expect(shownLogo(result.current)).toBe(SAVED_LOGO);
    expect(result.current.ids().logoMediaId).toBe(SAVED_LOGO);
    expect(result.current.pending).toBe(false);
  });

  it("never sends a file when /me says the server cannot take uploads, and keeps the saved logo (ruling T26)", () => {
    expect.assertions(5);

    const seen = stubApi({});
    const { result } = renderHook(() => useProfileImages(PROFILE, false));

    expect([result.current.logo.unavailable, result.current.cover.unavailable]).toStrictEqual([true, true]);

    act(() => {
      result.current.logo.add([jpeg()]);
      result.current.cover.add([jpeg()]);
    });

    expect(seen).toHaveLength(0);
    expect(shownLogo(result.current)).toBe(SAVED_LOGO);
    expect(result.current.ids().logoMediaId).toBe(SAVED_LOGO);
    expect(result.current.pending).toBe(false);
  });

  it("clears the logo only when it is removed", () => {
    expect.assertions(1);

    stubApi({});
    const { result } = renderHook(() => useProfileImages(PROFILE));

    act(() => {
      result.current.logo.remove(SAVED_LOGO);
    });

    expect(result.current.ids().logoMediaId).toBeNull();
  });
});
