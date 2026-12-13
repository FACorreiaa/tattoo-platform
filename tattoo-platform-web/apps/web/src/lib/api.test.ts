import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { empty, json, stubApi } from "@/testing/stubApi.ts";

import { apiClient, isStudioChanged, onStudioChanged, setActiveTenantId } from "./api.ts";

const TENANT = "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa";

describe("the API client", () => {
  afterEach(() => {
    setActiveTenantId(undefined);
    vi.unstubAllGlobals();
  });

  it("sends the active studio's id as X-Tp-Tenant on every request", async () => {
    expect.assertions(2);

    const headers: (string | null)[] = [];
    stubApi({
      "GET /clients": (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return Response.json({ items: [], total: 0 });
      },
      "POST /auth/logout": (request) => {
        headers.push(request.headers.get("X-Tp-Tenant"));
        return new Response(undefined, { status: 204 });
      },
    });
    setActiveTenantId(TENANT);
    await apiClient.GET("/clients");
    await apiClient.POST("/auth/logout");

    expect(headers).toStrictEqual([TENANT, TENANT]);
    expect(headers).toHaveLength(2);
  });

  it("sends no header while no studio is active", async () => {
    expect.assertions(1);

    let header: string | null = "unset";
    stubApi({
      "POST /auth/logout": (request) => {
        header = request.headers.get("X-Tp-Tenant");
        return empty()(request);
      },
    });
    await apiClient.POST("/auth/logout");

    expect(header).toBeNull();
  });

  it("tells the listeners when a write answers 409 studio_changed", async () => {
    expect.assertions(3);

    stubApi({ "POST /auth/logout": json(409, { code: "studio_changed", message: "x" }) });
    const listener = vi.fn<() => void>();
    const off = onStudioChanged(listener);
    const { error } = await apiClient.POST("/auth/logout");
    off();
    await apiClient.POST("/auth/logout");

    expect(isStudioChanged(error)).toBe(true);
    expect(listener).toHaveBeenCalledTimes(1);
    expect(isStudioChanged({ code: "internal", message: "x" })).toBe(false);
  });
});
