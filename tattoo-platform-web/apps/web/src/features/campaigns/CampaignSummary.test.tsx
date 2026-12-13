import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";

import { SENT } from "./campaignFixtures.ts";
import type { Campaign } from "./campaignQueries.ts";
import { CampaignSummary } from "./CampaignSummary.tsx";

function show(campaign: Campaign): void {
  function Page(): ReactElement {
    return <CampaignSummary campaign={campaign} />;
  }
  renderRoutes({ "/app/campaigns/$campaignId": Page }, `/app/campaigns/${campaign.id}`);
}

describe(CampaignSummary, () => {
  afterEach(cleanup);

  it("shows a sent WhatsApp campaign's counts and the way to its queue", async () => {
    expect.assertions(3);

    show(SENT);

    await expect(screen.findByRole("heading", { level: 1, name: SENT.name })).resolves.toBeDefined();
    expect(screen.getByText("5")).toBeDefined();
    expect(screen.getByRole("link", { name: m.campaign_open_queue() }).getAttribute("href")).toBe(
      `/app/campaigns/${SENT.id}/queue`,
    );
  });

  it("gives an email campaign no queue", async () => {
    expect.assertions(1);

    show({ ...SENT, channel: "email" });
    await screen.findByRole("heading", { level: 1, name: SENT.name });

    expect(screen.queryByRole("link", { name: m.campaign_open_queue() })).toBeNull();
  });
});
