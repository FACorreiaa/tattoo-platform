import { cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { useChunk } from "./useChunk.ts";

function Part(): undefined {
  return undefined;
}

describe(useChunk, () => {
  afterEach(cleanup);

  it("has a part that came before from the first render, so that a page gone back to is as tall as it was", async () => {
    expect.hasAssertions();

    const load = (): Promise<typeof Part> => Promise.resolve(Part);
    const first = renderHook(() => useChunk(load));
    await waitFor(() => {
      expect(first.result.current.Part).toBe(Part);
    });
    first.unmount();
    const seen: unknown[] = [];
    renderHook(() => {
      seen.push(useChunk(load).Part);
    });

    expect(seen[0]).toBe(Part);
  });
});
