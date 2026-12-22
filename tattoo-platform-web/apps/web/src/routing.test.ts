import { createMemoryHistory, createRouter } from "@tanstack/react-router";
import { describe, expect, it } from "vite-plus/test";

import { routeTree } from "@/routeTree.gen.ts";

const STUDIO_PAGE = "/$slug/";

function routeIdFor(pathname: string): string | undefined {
  const router = createRouter({ routeTree, history: createMemoryHistory({ initialEntries: [pathname] }) });
  const id: unknown = router.getMatchedRoutes(pathname)[2]?.id;
  return typeof id === "string" ? id : undefined;
}

describe("route precedence", () => {
  it.each([
    ["/login", "/login"],
    ["/app", "/app/"],
    ["/auth/verify", "/auth/verify"],
    ["/app/clients", "/app/clients/"],
    ["/app/clients/new", "/app/clients/new"],
    ["/app/guests", "/app/guests"],
    ["/app/clients/00000000-0000-4000-8000-000000000001", "/app/clients/$clientId"],
    ["/app/campaigns", "/app/campaigns/"],
    ["/app/campaigns/new", "/app/campaigns/new"],
    ["/app/campaigns/30000000-0000-4000-8000-000000000001", "/app/campaigns/$campaignId/"],
    ["/app/campaigns/30000000-0000-4000-8000-000000000001/queue", "/app/campaigns/$campaignId/queue"],
    ["/u/tok-1", "/u/$token"],
  ])("%s is its own route, never the studio page", (pathname, id) => {
    expect(routeIdFor(pathname)).toBe(id);
  });

  it("sends any other single segment to the studio page", () => {
    expect(routeIdFor("/demo")).toBe(STUDIO_PAGE);
  });

  it("sends a studio's /p/{id} to its post page", () => {
    expect(routeIdFor("/demo/p/40000000-0000-4000-8000-000000000001")).toBe("/$slug/p/$postId");
  });

  it("sends a studio's /poll/{id} to its poll page", () => {
    expect(routeIdFor("/demo/poll/50000000-0000-4000-8000-000000000001")).toBe("/$slug/poll/$pollId");
  });

  it("sends a studio's /intake to its quote form", () => {
    expect(routeIdFor("/demo/intake")).toBe("/$slug/intake");
  });
});
