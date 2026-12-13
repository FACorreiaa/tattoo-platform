import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { json, stubApi } from "@/testing/stubApi.ts";

import { CampaignComposer } from "./CampaignComposer.tsx";
import { DRAFT, PREVIEW, TIERS } from "./campaignFixtures.ts";
import type { Campaign } from "./campaignQueries.ts";

const BASE: Routes = {
  "GET /vip/tiers": json(200, TIERS),
  "GET /guest-spots": json(200, { items: [], total: 0 }),
  "GET /campaigns/defaults": json(200, { subject: "Novidades", body: "Olá {name}." }),
};
const PREVIEW_KEY = `GET /campaigns/${DRAFT.id}/preview`;

const saved = vi.fn<(campaign: Campaign) => void>();
const sent = vi.fn<(campaign: Campaign) => void>();

function show(routes: Routes, campaign?: Campaign): ReturnType<typeof stubApi> {
  const seen = stubApi({ ...BASE, ...routes });
  function Page(): ReactElement {
    return <CampaignComposer studioSlug="demo" campaign={campaign} onSaved={saved} onSent={sent} />;
  }
  renderRoutes({ "/app/campaigns/new": Page }, "/app/campaigns/new");
  return seen;
}

function bodyField(): HTMLTextAreaElement {
  const field = screen.getByLabelText(m.campaign_body_label());
  if (!(field instanceof HTMLTextAreaElement)) {
    throw new TypeError("the body is not a textarea");
  }
  return field;
}

describe(CampaignComposer, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
    saved.mockReset();
    sent.mockReset();
  });

  it("starts from the default template of the kind and channel", async () => {
    expect.hasAssertions();

    show({});

    await waitFor(() => {
      expect(bodyField().value).toBe("Olá {name}.");
    });

    expect(screen.getByLabelText<HTMLInputElement>(m.campaign_subject_label()).value).toBe("Novidades");
  });

  it("inserts {name} at the caret when its chip is pressed", async () => {
    expect.assertions(1);

    show({});
    await screen.findByRole("button", { name: "{name}" });
    fireEvent.change(bodyField(), { target: { value: "Olá , até breve." } });
    bodyField().setSelectionRange(4, 4);
    fireEvent.click(screen.getByRole("button", { name: "{name}" }));

    expect(bodyField().value).toBe("Olá {name}, até breve.");
  });

  it("marks the body when the API answers tier_placeholder_needs_tiers", async () => {
    expect.assertions(3);

    const seen = show({
      "POST /campaigns": json(422, { code: "tier_placeholder_needs_tiers", message: "{tier} needs tiers" }),
    });
    await screen.findByRole("checkbox", { name: m.campaign_audience_untiered() });
    fireEvent.change(screen.getByLabelText(m.campaign_name_label()), { target: { value: "Inverno" } });
    fireEvent.click(screen.getByRole("checkbox", { name: m.campaign_audience_untiered() }));
    fireEvent.change(bodyField(), { target: { value: "Tens {discount} de desconto." } });
    fireEvent.click(screen.getByRole("button", { name: m.campaign_save() }));

    await expect(screen.findByText(m.campaign_error_tier_placeholder())).resolves.toBeDefined();
    expect(bodyField().getAttribute("aria-invalid")).toBe("true");
    expect(seen.find(({ key }) => key === "POST /campaigns")?.body).toMatchObject({
      kind: "promo",
      channel: "email",
      name: "Inverno",
      audience: { tierIds: [], includeUntiered: true },
      subject: "Novidades",
      body: "Tens {discount} de desconto.",
    });
  });

  it("asks nothing of the API while the name is blank or no audience is chosen", async () => {
    expect.assertions(3);

    const seen = show({});
    fireEvent.click(await screen.findByRole("button", { name: m.campaign_save() }));

    await expect(screen.findByText(m.campaign_error_name())).resolves.toBeDefined();
    expect(screen.getByText(m.campaign_error_audience())).toBeDefined();
    expect(seen.filter(({ key }) => key === "POST /campaigns")).toHaveLength(0);
  });

  it("previews a saved draft and confirms the send with the eligible count", async () => {
    expect.hasAssertions();

    const seen = show(
      {
        [PREVIEW_KEY]: json(200, PREVIEW),
        [`POST /campaigns/${DRAFT.id}/send`]: json(200, { ...DRAFT, status: "sent" }),
      },
      DRAFT,
    );
    fireEvent.click(await screen.findByRole("button", { name: m.campaign_send() }));
    const dialog = await screen.findByRole("dialog");

    expect(within(dialog).getByRole("heading", { name: m.campaign_send_confirm_other({ count: "12" }) })).toBeDefined();

    fireEvent.click(within(dialog).getByRole("button", { name: m.campaign_send_confirm_action() }));
    await waitFor(() => {
      expect(sent).toHaveBeenCalledTimes(1);
    });

    expect(seen.filter(({ key }) => key === `POST /campaigns/${DRAFT.id}/send`)).toHaveLength(1);
  });

  it("drops the preview once the draft is edited, until it is saved again", async () => {
    expect.assertions(2);

    show({ [PREVIEW_KEY]: json(200, PREVIEW) }, DRAFT);
    await screen.findByRole("button", { name: m.campaign_send() });
    fireEvent.change(screen.getByLabelText(m.campaign_name_label()), { target: { value: "Outro nome" } });

    expect(screen.queryByRole("button", { name: m.campaign_send() })).toBeNull();
    expect(screen.getByText(m.campaign_preview_stale())).toBeDefined();
  });

  it("warns that a chosen tier no longer exists", async () => {
    expect.assertions(1);

    show({ [PREVIEW_KEY]: json(200, { ...PREVIEW, missingTierIds: ["gone"] }) }, DRAFT);

    await expect(screen.findByText(m.campaign_preview_missing_tiers())).resolves.toBeDefined();
  });
});
