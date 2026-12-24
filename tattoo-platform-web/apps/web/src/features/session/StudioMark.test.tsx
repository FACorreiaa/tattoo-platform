import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import type { MemberRole } from "@/lib/members.ts";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { sessionAs } from "@/testing/session.tsx";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { empty, json, pause, stubApi } from "@/testing/stubApi.ts";

import { initials } from "./initials.ts";
import { StudioMark } from "./StudioMark.tsx";

const SETTLE_MS = 20;
const LOGO = {
  mediaId: "40000000-0000-4000-8000-000000000001",
  width: 900,
  height: 900,
  sources: [
    { box: 400, width: 400, height: 400, url: "/api/media/logo/400.png" },
    { box: 800, width: 800, height: 800, url: "/api/media/logo/800.png" },
  ],
};

function markFor(role: MemberRole, profile: Handler, uploads = true): SeenRequest[] {
  const seen = stubApi({ "GET /studio/profile": profile });
  const session = sessionAs(role, uploads);
  const mark = <StudioMark session={session} />;
  renderRoutes({ "/app": () => mark }, "/app");
  return seen;
}

describe(StudioMark, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it.each([
    ["Estúdio Tinta Demo", "ET"],
    ["Hugorochabeta", "H"],
    ["  agulha   & tinta ", "AT"],
    ["Ímpar", "Í"],
    ["…", ""],
  ])("reads the initials of %j as %j", (name, expected) => {
    expect.assertions(1);

    expect(initials(name)).toBe(expected);
  });

  it("shows the studio's logo, small and without a name of its own", async () => {
    expect.hasAssertions();

    markFor("artist", json(200, { bio: "", links: [], logo: LOGO }));

    await waitFor(() => {
      expect(document.querySelector("img")?.getAttribute("src")).toBe("/api/media/logo/400.png");
    });

    expect(document.querySelector("img")?.getAttribute("alt")).toBe("");
  });

  it.each([
    ["without a logo", json(200, { bio: "", links: [] })],
    ["when the profile cannot be had", empty(404)],
  ])("shows the initials %s", async (_when, profile) => {
    expect.assertions(1);

    markFor("owner", profile);

    await expect(screen.findByText("ET")).resolves.toBeDefined();
  });

  it("shows the initials while the server has no images to serve, and asks for nothing", async () => {
    expect.assertions(2);

    const seen = markFor("owner", json(200, { bio: "", links: [], logo: LOGO }), false);

    await expect(screen.findByText("ET")).resolves.toBeDefined();

    await pause(SETTLE_MS);

    expect(seen).toStrictEqual([]);
  });

  it("shows a guest the initials without asking for the profile, which is the staff's", async () => {
    expect.assertions(2);

    const seen = markFor("guest", json(200, { bio: "", links: [], logo: LOGO }));

    await expect(screen.findByText("ET")).resolves.toBeDefined();

    await pause(SETTLE_MS);

    expect(seen).toStrictEqual([]);
  });
});
