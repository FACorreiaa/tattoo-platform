import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vite-plus/test";

import { LOCALE_STORAGE_KEY } from "@/features/i18n/locale.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, gated, held, json, pause, stubApi } from "@/testing/stubApi.ts";

import { ANA_MESSAGE, BEA_MESSAGE, CAMPAIGN_ID } from "./campaignFixtures.ts";
import { WhatsAppQueue } from "./WhatsAppQueue.tsx";

const QUEUE = `GET /campaigns/${CAMPAIGN_ID}/queue`;
const MARK_ANA = `POST /campaign-messages/${ANA_MESSAGE.id}/status`;
const MARK_BEA = `POST /campaign-messages/${BEA_MESSAGE.id}/status`;

/** A message whose text uses {page}: no stored link, since each open mints a fresh personal link. */
const PAGE_MESSAGE = { ...ANA_MESSAGE, body: "Olá Ana, vê a tua página: {page}", waLink: "" };
const OPEN_ANA = `POST /campaigns/${CAMPAIGN_ID}/messages/${ANA_MESSAGE.id}/open`;
const FRESH_LINK = "https://wa.me/351912345678?text=Ol%C3%A1%20Ana%20https%3A%2F%2Ftp.test%2Fc%2Ftoken";

interface FakeTab {
  opener: unknown;
  location: { replace: ReturnType<typeof vi.fn> };
  close: ReturnType<typeof vi.fn>;
}

/** Stands in for the tab `window.open` returns; `blocked` is a browser that refused the popup. */
function stubOpen(blocked = false): { open: ReturnType<typeof vi.fn>; tab: FakeTab } {
  const tab: FakeTab = {
    opener: {},
    location: { replace: vi.fn<(url: string) => void>() },
    close: vi.fn<() => void>(),
  };
  // oxlint-disable-next-line unicorn/no-null -- a blocked popup is `null`
  const open = vi.fn<(url: string, target: string) => FakeTab | null>(() => (blocked ? null : tab));
  vi.stubGlobal("open", open);
  return { open, tab };
}

function Page(): ReactElement {
  return <WhatsAppQueue studioSlug="demo" campaignId={CAMPAIGN_ID} />;
}

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi({ [QUEUE]: json(200, { items: [ANA_MESSAGE, BEA_MESSAGE], total: 2 }), ...routes });
  renderRoutes({ "/app/campaigns/$campaignId/queue": Page }, `/app/campaigns/${CAMPAIGN_ID}/queue`);
  return seen;
}

function showPage(routes: Routes): ReturnType<typeof stubApi> {
  return show({ [QUEUE]: json(200, { items: [PAGE_MESSAGE, BEA_MESSAGE], total: 2 }), ...routes });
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

  describe("a message with a personal link ({page})", () => {
    it("shows the phone from the message, with no stored link to read it from", async () => {
      expect.assertions(2);

      showPage({});

      await expect(screen.findByText("+351912345678")).resolves.toBeDefined();
      expect(screen.queryByRole("link", { name: m.queue_open_whatsapp() })).toBeNull();
    });

    it("opens a tab at once, before the link is back, then sends it to the fresh link", async () => {
      expect.hasAssertions();

      const { open, tab } = stubOpen();
      const answer = held();
      const seen = showPage({ [OPEN_ANA]: answer.handler });
      fireEvent.click(await screen.findByRole("button", { name: m.queue_open_whatsapp() }));

      // Inside the click itself: a window opened after an await is a blocked popup on a phone.
      expect(open.mock.calls).toStrictEqual([["", "_blank"]]);
      expect(tab.opener).toBeNull();
      expect(tab.location.replace).not.toHaveBeenCalled();

      answer.release(Response.json({ waLink: FRESH_LINK }));

      await waitFor(() => {
        expect(tab.location.replace.mock.calls).toStrictEqual([[FRESH_LINK]]);
      });

      expect(seen.filter(({ key }) => key === OPEN_ANA)).toHaveLength(1);
    });

    it("asks for one link when the button is pressed twice", async () => {
      expect.hasAssertions();

      const { open } = stubOpen();
      const answer = gated(json(200, { waLink: FRESH_LINK }));
      const seen = showPage({ [OPEN_ANA]: answer.handler });
      const button = await screen.findByRole("button", { name: m.queue_open_whatsapp() });
      fireEvent.click(button);
      fireEvent.click(button);
      await pause(50);

      expect(open).toHaveBeenCalledTimes(1);
      expect(seen.filter(({ key }) => key === OPEN_ANA)).toHaveLength(1);

      answer.open();
    });

    it("closes the tab and says why when the client withdrew consent, keeping the card", async () => {
      expect.assertions(3);

      const { tab } = stubOpen();
      showPage({ [OPEN_ANA]: json(409, { code: "consent_withdrawn", message: "withdrawn" }) });
      fireEvent.click(await screen.findByRole("button", { name: m.queue_open_whatsapp() }));

      await expect(screen.findByText(m.queue_consent_withdrawn())).resolves.toBeDefined();
      expect(tab.close).toHaveBeenCalledTimes(1);
      expect(screen.getByRole("button", { name: m.queue_skip() })).toBeDefined();
    });

    it("closes the tab and moves on when someone else already handled the message", async () => {
      expect.assertions(2);

      const { tab } = stubOpen();
      showPage({ [OPEN_ANA]: json(409, { code: "message_not_queued", message: "not queued" }) });
      fireEvent.click(await screen.findByRole("button", { name: m.queue_open_whatsapp() }));

      await expect(screen.findByRole("heading", { level: 2, name: "Beatriz Lima" })).resolves.toBeDefined();
      expect(tab.close).toHaveBeenCalledTimes(1);
    });

    it("says the message could not be opened on any other failure", async () => {
      expect.assertions(2);

      const { tab } = stubOpen();
      showPage({ [OPEN_ANA]: json(500, { code: "internal", message: "boom" }) });
      fireEvent.click(await screen.findByRole("button", { name: m.queue_open_whatsapp() }));

      await expect(screen.findByText(m.whatsapp_open_failed())).resolves.toBeDefined();
      expect(tab.close).toHaveBeenCalledTimes(1);
    });

    it("offers the fresh link to press when the browser blocked the new tab", async () => {
      expect.assertions(3);

      stubOpen(true);
      showPage({ [OPEN_ANA]: json(200, { waLink: FRESH_LINK }) });
      fireEvent.click(await screen.findByRole("button", { name: m.queue_open_whatsapp() }));
      const link = await screen.findByRole("link", { name: m.queue_open_whatsapp() });

      expect(link.getAttribute("href")).toBe(FRESH_LINK);
      expect(link.getAttribute("rel")).toBe("noopener noreferrer");
      expect(screen.getByText(m.whatsapp_open_blocked())).toBeDefined();
    });
  });
});
