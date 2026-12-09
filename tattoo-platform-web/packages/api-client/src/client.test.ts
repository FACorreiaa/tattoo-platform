import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { createApiClient } from "./index.ts";

/** Replaces the global fetch with one that records each Request and answers `body`. No network. */
function stubFetch(body: unknown): Request[] {
  const seen: Request[] = [];
  vi.stubGlobal("fetch", (request: Request) => {
    seen.push(request);
    return Promise.resolve(Response.json(body));
  });
  return seen;
}

describe(createApiClient, () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("joins the base URL and sends cookies", async () => {
    expect.assertions(3);

    const seen = stubFetch({ status: "ok" });
    const { data } = await createApiClient("http://x").GET("/healthz");
    const [request] = seen;

    expect(request).toHaveProperty("url", "http://x/healthz");
    expect(request).toHaveProperty("credentials", "include");
    expect(data).toStrictEqual({ status: "ok" });
  });

  it("reads the global fetch on every call, so a client made at import time still meets a later stub", async () => {
    expect.assertions(1);

    const client = createApiClient("http://x");
    const seen = stubFetch({ status: "ok" });
    await client.GET("/healthz");

    expect(seen).toHaveLength(1);
  });
});
