import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import { DRAFT, SENT } from "./campaignFixtures.ts";
import { CampaignsPage } from "./CampaignsPage.tsx";

describe(CampaignsPage, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("tells a guest the campaigns are not theirs, and asks the API nothing", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    renderAsMember("guest", CampaignsPage, "/app/campaigns");

    await expect(screen.findByText(m.forbidden_for_guest())).resolves.toBeDefined();
    expect(seen).toHaveLength(0);
  });

  it("lists the campaigns with their kind, channel, status and counts", async () => {
    expect.assertions(4);

    stubApi({ "GET /campaigns": json(200, { items: [SENT, { ...DRAFT, id: "draft-2" }], total: 2 }) });
    renderAsMember("artist", CampaignsPage, "/app/campaigns");
    const links = await screen.findAllByRole("link", { name: SENT.name });

    expect(links[0]?.getAttribute("href")).toBe(`/app/campaigns/${SENT.id}`);
    expect(screen.getAllByText(m.campaign_counts_queued())).toHaveLength(1);
    expect(screen.getByText(m.campaign_status_draft(), { exact: false })).toBeDefined();
    expect(screen.getByRole("link", { name: m.campaigns_new() }).getAttribute("href")).toBe("/app/campaigns/new");
  });

  it("says what will appear when there are no campaigns yet", async () => {
    expect.assertions(1);

    stubApi({ "GET /campaigns": json(200, { items: [], total: 0 }) });
    renderAsMember("owner", CampaignsPage, "/app/campaigns");

    await expect(screen.findByText(m.campaigns_empty())).resolves.toBeDefined();
  });
});
