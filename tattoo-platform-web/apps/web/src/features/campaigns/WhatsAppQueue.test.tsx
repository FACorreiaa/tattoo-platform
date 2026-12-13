import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, gated, json, pause, stubApi } from "@/testing/stubApi.ts";

import { ANA_MESSAGE, BEA_MESSAGE, CAMPAIGN_ID } from "./campaignFixtures.ts";
import { WhatsAppQueue } from "./WhatsAppQueue.tsx";

const QUEUE = `GET /campaigns/${CAMPAIGN_ID}/queue`;
const MARK_ANA = `POST /campaign-messages/${ANA_MESSAGE.id}/status`;
const MARK_BEA = `POST /campaign-messages/${BEA_MESSAGE.id}/status`;

function Page(): ReactElement {
  return <WhatsAppQueue studioSlug="demo" campaignId={CAMPAIGN_ID} />;
}

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi({ [QUEUE]: json(200, { items: [ANA_MESSAGE, BEA_MESSAGE], total: 2 }), ...routes });
  renderRoutes({ "/app/campaigns/$campaignId/queue": Page }, `/app/campaigns/${CAMPAIGN_ID}/queue`);
  return seen;
}

describe(WhatsAppQueue, () => {
  beforeEach(() => {
    localStorage.setItem(LOCALE_STORAGE_KEY, "pt-PT");
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  it("opens WhatsApp at the message's own link, in a new tab", async () => {
    expect.assertions(3);

    show({});
    const link = await screen.findByRole("link", { name: m.queue_open_whatsapp() });

    expect(link.getAttribute("href")).toBe(ANA_MESSAGE.waLink);
    expect(link.getAttribute("target")).toBe("_blank");
    expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  });

  it("shows the client's name, phone and the progress", async () => {
    expect.assertions(3);

    show({});

    await expect(screen.findByRole("heading", { level: 2, name: "Ana Sousa" })).resolves.toBeDefined();
    expect(screen.getByText("+351912345678")).toBeDefined();
    expect(screen.getByText(m.queue_progress({ index: "1", total: "2" }))).toBeDefined();
  });

  it("posts sent, moves to the next card and puts focus on its heading", async () => {
    expect.hasAssertions();

    const seen = show({ [MARK_ANA]: empty(204) });
    fireEvent.click(await screen.findByRole("button", { name: m.queue_mark_sent() }));
    const next = await screen.findByRole("heading", { level: 2, name: "Beatriz Lima" });

    expect(seen.find(({ key }) => key === MARK_ANA)?.body).toStrictEqual({ status: "sent" });
    expect(screen.getByText(m.queue_progress({ index: "2", total: "2" }))).toBeDefined();

    await waitFor(() => {
      expect(document.activeElement).toBe(next);
    });
  });

  it("says the queue is done after the last card", async () => {
    expect.assertions(2);

    const seen = show({ [MARK_ANA]: empty(204), [MARK_BEA]: empty(204) });
    fireEvent.click(await screen.findByRole("button", { name: m.queue_skip() }));
    await screen.findByRole("heading", { level: 2, name: "Beatriz Lima" });
    fireEvent.click(screen.getByRole("button", { name: m.queue_mark_sent() }));

    await expect(screen.findByRole("heading", { level: 2, name: m.queue_done() })).resolves.toBeDefined();
    expect(seen.find(({ key }) => key === MARK_ANA)?.body).toStrictEqual({ status: "skipped" });
  });

  it("keeps the card and offers Saltar when the client withdrew their consent", async () => {
    expect.assertions(3);

    show({ [MARK_ANA]: json(409, { code: "consent_withdrawn", message: "withdrawn" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.queue_mark_sent() }));

    await expect(screen.findByText(m.queue_consent_withdrawn())).resolves.toBeDefined();
    expect(screen.getByRole("heading", { level: 2, name: "Ana Sousa" })).toBeDefined();
    expect(screen.getByRole("button", { name: m.queue_skip() })).toBeDefined();
  });

  it("moves on when someone else already handled the message", async () => {
    expect.assertions(1);

    show({ [MARK_ANA]: json(409, { code: "message_not_queued", message: "not queued" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.queue_mark_sent() }));

    await expect(screen.findByRole("heading", { level: 2, name: "Beatriz Lima" })).resolves.toBeDefined();
  });

  it("moves on when the message no longer exists", async () => {
    expect.assertions(1);

    show({ [MARK_ANA]: json(404, { code: "message_not_found", message: "gone" }) });
    fireEvent.click(await screen.findByRole("button", { name: m.queue_mark_sent() }));

    await expect(screen.findByRole("heading", { level: 2, name: "Beatriz Lima" })).resolves.toBeDefined();
  });

  it("holds both actions while one mark is on its way", async () => {
    expect.hasAssertions();

    const answer = gated(empty(204));
    const seen = show({ [MARK_ANA]: answer.handler });
    fireEvent.click(await screen.findByRole("button", { name: m.queue_mark_sent() }));
    fireEvent.click(screen.getByRole("button", { name: m.queue_skip() }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: m.queue_skip() }).hasAttribute("disabled")).toBe(true);
    });
    fireEvent.click(screen.getByRole("button", { name: m.queue_skip() }));
    await pause(50);

    expect(seen.filter(({ key }) => key === MARK_ANA)).toStrictEqual([
      expect.objectContaining({ body: { status: "sent" } }),
    ]);

    answer.open();

    await expect(screen.findByRole("heading", { level: 2, name: "Beatriz Lima" })).resolves.toBeDefined();
  });

  it("says there is nothing to send for an empty queue", async () => {
    expect.assertions(1);

    show({ [QUEUE]: json(200, { items: [], total: 0 }) });

    await expect(screen.findByText(m.queue_empty())).resolves.toBeDefined();
  });
});
