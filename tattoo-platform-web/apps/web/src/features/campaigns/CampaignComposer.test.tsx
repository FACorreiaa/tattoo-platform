import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { gated, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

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

function formOf(field: HTMLElement): HTMLFormElement {
  const form = field.closest("form");
  if (form === null) {
    throw new TypeError("the field is outside a form");
  }
  return form;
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

  it("marks the body when the API answers discount_placeholder_needs_discount", async () => {
    expect.assertions(3);

    show({
      "POST /campaigns": json(422, { code: "discount_placeholder_needs_discount", message: "a tier gives 0%" }),
    });
    await screen.findByRole("checkbox", { name: "Bronze" });
    fireEvent.change(screen.getByLabelText(m.campaign_name_label()), { target: { value: "Inverno" } });
    fireEvent.click(screen.getByRole("checkbox", { name: "Bronze" }));
    fireEvent.change(bodyField(), { target: { value: "Tens {discount} de desconto." } });
    fireEvent.click(screen.getByRole("button", { name: m.campaign_save() }));

    await expect(screen.findByText(m.campaign_error_discount_placeholder())).resolves.toBeDefined();
    expect(bodyField().getAttribute("aria-invalid")).toBe("true");
    expect(screen.queryByText(m.campaign_save_failed())).toBeNull();
  });

  it("says why the preview is refused when a tier of the audience now gives 0%", async () => {
    expect.assertions(1);

    show(
      { [PREVIEW_KEY]: json(422, { code: "discount_placeholder_needs_discount", message: "a tier gives 0%" }) },
      DRAFT,
    );

    await expect(screen.findByText(m.campaign_error_discount_placeholder())).resolves.toBeDefined();
  });

  it("asks for a link when only the subject uses {link}, and sends it", async () => {
    expect.hasAssertions();

    const stored: Campaign = {
      ...DRAFT,
      channel: "email",
      subject: "Vê {link}",
      body: "Olá {name}.",
      linkUrl: "https://example.test/p",
    };
    const seen = show({ "POST /campaigns": json(201, stored) });
    await screen.findByRole("checkbox", { name: "Bronze" });

    expect(screen.queryByLabelText(m.campaign_link_label())).toBeNull();

    fireEvent.change(screen.getByLabelText(m.campaign_name_label()), { target: { value: "Novo trabalho" } });
    fireEvent.click(screen.getByRole("checkbox", { name: "Bronze" }));
    fireEvent.change(screen.getByLabelText(m.campaign_subject_label()), { target: { value: "Vê {link}" } });
    fireEvent.change(await screen.findByLabelText(m.campaign_link_label()), {
      target: { value: "https://example.test/p" },
    });
    fireEvent.click(screen.getByRole("button", { name: m.campaign_save() }));

    await waitFor(() => {
      expect(seen.find(({ key }) => key === "POST /campaigns")?.body).toMatchObject({
        subject: "Vê {link}",
        body: "Olá {name}.",
        linkUrl: "https://example.test/p",
      });
    });

    expect(screen.getByLabelText<HTMLInputElement>(m.campaign_link_label()).value).toBe("https://example.test/p");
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

  it("never shows the old count after an edit is saved, and confirms the new one", async () => {
    expect.hasAssertions();

    const fresh = gated(json(200, { ...PREVIEW, eligible: 3 }));
    show(
      {
        [PREVIEW_KEY]: onceThen(json(200, PREVIEW), fresh.handler),
        [`PUT /campaigns/${DRAFT.id}`]: json(200, { ...DRAFT, name: "Outro nome" }),
      },
      DRAFT,
    );
    const before = m.campaign_preview_eligible_other({ count: "12" });
    await screen.findByText(before);
    fireEvent.change(screen.getByLabelText(m.campaign_name_label()), { target: { value: "Outro nome" } });
    fireEvent.click(screen.getByRole("button", { name: m.campaign_save() }));
    await waitFor(() => {
      expect(saved).toHaveBeenCalledTimes(1);
    });

    expect(screen.queryByText(before)).toBeNull();
    expect(screen.queryByRole("button", { name: m.campaign_send() })).toBeNull();

    fresh.open();
    fireEvent.click(await screen.findByRole("button", { name: m.campaign_send() }));
    const dialog = await screen.findByRole("dialog");

    expect(within(dialog).getByRole("heading", { name: m.campaign_send_confirm_other({ count: "3" }) })).toBeDefined();
  });

  it("saves once when the form is submitted twice before the answer", async () => {
    expect.hasAssertions();

    const answer = gated(json(200, { ...DRAFT, name: "Outro nome" }));
    const seen = show({ [PREVIEW_KEY]: json(200, PREVIEW), [`PUT /campaigns/${DRAFT.id}`]: answer.handler }, DRAFT);
    await screen.findByRole("button", { name: m.campaign_send() });
    const name = screen.getByLabelText(m.campaign_name_label());
    fireEvent.change(name, { target: { value: "Outro nome" } });
    fireEvent.submit(formOf(name));
    fireEvent.submit(formOf(name));
    await pause(50);
    answer.open();
    await waitFor(() => {
      expect(saved).toHaveBeenCalledTimes(1);
    });

    expect(seen.filter(({ key }) => key === `PUT /campaigns/${DRAFT.id}`)).toHaveLength(1);
  });

  it("warns that a chosen tier no longer exists", async () => {
    expect.assertions(1);

    show({ [PREVIEW_KEY]: json(200, { ...PREVIEW, missingTierIds: ["gone"] }) }, DRAFT);

    await expect(screen.findByText(m.campaign_preview_missing_tiers())).resolves.toBeDefined();
  });
});
