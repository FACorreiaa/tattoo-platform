import { describe, expect, it, vi } from "vite-plus/test";

import { loadSendReference } from "./loadSendReference.ts";

const imports = vi.hoisted(() => ({ count: 0 }));

vi.mock(import("./sendReference.ts"), (load) => {
  imports.count += 1;
  if (imports.count === 1) {
    throw new TypeError("Failed to fetch dynamically imported module");
  }
  return load();
});

describe(loadSendReference, () => {
  it("is nothing when the chunk does not arrive, and asks for it again the next time", async () => {
    expect.assertions(2);

    await expect(loadSendReference()).resolves.toBeUndefined();
    await expect(loadSendReference()).resolves.toHaveProperty("sendReference");
  });
});
