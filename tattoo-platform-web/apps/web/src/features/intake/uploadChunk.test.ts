import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";

import type { loadSendReference } from "./loadSendReference.ts";
import { add, image, open, stubPreviews, working } from "./uploadsHarness.ts";

vi.mock(import("./loadSendReference.ts"), async (load) => {
  const actual = await load();
  return {
    // The harness's own first load, then a chunk that does not arrive once, then the chunk.
    loadSendReference: vi
      .fn<typeof loadSendReference>(actual.loadSendReference)
      .mockImplementationOnce(actual.loadSendReference)
      .mockResolvedValueOnce(undefined),
  };
});

describe("the upload's code", () => {
  beforeEach(() => {
    stubPreviews();
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  it("asks for a reload when it does not arrive, and the next image goes when it does", async () => {
    expect.assertions(1);

    const form = open(working());
    await add(form, image("a.jpg"));
    await add(form, image("b.jpg"));

    expect(form.uploads().items).toMatchObject([
      { state: "failed", error: m.intake_refs_error_reload() },
      { state: "sent", mediaId: "m1" },
    ]);
  });
});
