import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { formatAgo } from "@/features/vip/vipFormat.ts";
import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import type { Routes } from "@/testing/stubApi.ts";
import { empty, gated, held, json, pause, stubApi } from "@/testing/stubApi.ts";

import { ClientInsights } from "./ClientInsights.tsx";
import { NO_INSIGHTS } from "./insightsFixtures.ts";
import type { ClientInsights as Insights } from "./insightsQueries.ts";

const ANA_ID = "00000000-0000-4000-8000-000000000001";
const INSIGHTS = `GET /clients/${ANA_ID}/insights`;
const MINT = `POST /clients/${ANA_ID}/link`;
const REVOKE = `POST /clients/${ANA_ID}/link/revoke`;
const LINK = "https://tp.test/c/a-fresh-token";
const LAST_AT = "2026-12-01T10:00:00Z";
const SEEN: Insights = {
  score: 42,
  status: "fading",
  lastAt: LAST_AT,
  consent: "granted",
  styles: [
    { styleId: "60000000-0000-4000-8000-000000000001", name: "Fine line", views: 3 },
    { styleId: "60000000-0000-4000-8000-000000000002", name: "Blackwork", views: 1 },
  ],
  recent: [],
};

function show(routes: Routes): ReturnType<typeof stubApi> {
  const seen = stubApi({ [INSIGHTS]: json(200, NO_INSIGHTS), ...routes });
  function Page(): ReactElement {
    return <ClientInsights studioSlug="demo" clientId={ANA_ID} />;
  }
  renderRoutes({ "/app/clients/$clientId": Page }, `/app/clients/${ANA_ID}`);
  return seen;
}

interface FakeClipboard {
  writeText: ReturnType<typeof vi.fn<(text: string) => Promise<void>>>;
  write: ReturnType<typeof vi.fn<(items: unknown[]) => Promise<void>>>;
}

/**
 * A clipboard that takes text only after the link is known (`writeText`); `write` refuses, as in a
 * browser without promise-backed clipboard items. `refuse` makes both fail: no clipboard at all.
 */
async function refuseItems(): Promise<void> {
  await Promise.resolve();
  throw new Error("no clipboard items");
}

function stubClipboard(refuse = false): FakeClipboard {
  async function writeText(): Promise<void> {
    await Promise.resolve();
    if (refuse) {
      throw new Error("no clipboard");
    }
  }
  const clipboard: FakeClipboard = {
    writeText: vi.fn<(text: string) => Promise<void>>(writeText),
    write: vi.fn<(items: unknown[]) => Promise<void>>(refuseItems),
  };
  vi.stubGlobal("navigator", { clipboard });
  return clipboard;
}

/** Keeps what it was given, as the browser's own `ClipboardItem` does. */
class FakeClipboardItem {
  public readonly items: Record<string, Promise<Blob>>;

  public constructor(items: Record<string, Promise<Blob>>) {
    this.items = items;
  }
}

function linkField(): HTMLInputElement {
  return screen.getByLabelText<HTMLInputElement>(m.client_link_field());
}

describe(ClientInsights, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows the engagement badge, the last visit and the consent", async () => {
    expect.assertions(3);

    show({ [INSIGHTS]: json(200, SEEN) });

    await expect(screen.findByText(m.client_engagement_fading())).resolves.toBeDefined();

    const last = m.client_insights_last({ when: formatAgo(LAST_AT) });

    expect(screen.getByText(last)).toBeDefined();
    expect(screen.getByText(m.client_insights_consent_granted())).toBeDefined();
  });

  it("lists the styles the client views, with the days each was seen", async () => {
    expect.assertions(3);

    show({ [INSIGHTS]: json(200, SEEN) });
    const styles = await screen.findByRole("list", { name: m.client_styles_title() });
    const rows = within(styles).getAllByRole("listitem");

    expect(rows).toHaveLength(2);
    expect(rows[0]?.textContent).toBe(`Fine line${m.client_styles_days_other({ count: "3" })}`);
    expect(rows[1]?.textContent).toBe(`Blackwork${m.client_styles_days_one({ count: "1" })}`);
  });

  it("says so when the client was never seen and has no styles yet", async () => {
    expect.assertions(4);

    show({});

    await expect(screen.findByText(m.client_engagement_never())).resolves.toBeDefined();
    expect(screen.getByText(m.client_styles_empty())).toBeDefined();
    expect(screen.getByText(m.client_insights_consent_unasked())).toBeDefined();
    expect(screen.queryByRole("list", { name: m.client_styles_title() })).toBeNull();
  });

  it("says the interest could not be loaded, and still offers the personal link", async () => {
    expect.assertions(2);

    show({ [INSIGHTS]: json(404, { code: "client_not_found", message: "gone" }) });

    await expect(screen.findByText(m.client_insights_failed())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.client_link_copy() })).toBeDefined();
  });

  describe("the personal link", () => {
    it("mints a link, copies it and says the earlier ones keep working", async () => {
      expect.assertions(4);

      const clipboard = stubClipboard();
      const seen = show({ [MINT]: json(201, { url: LINK }) });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_copy() }));

      await expect(screen.findByText(m.client_link_copied())).resolves.toBeDefined();
      expect(clipboard.writeText.mock.calls).toStrictEqual([[LINK]]);
      expect(linkField().value).toBe(LINK);
      expect(seen.filter(({ key }) => key === MINT)).toHaveLength(1);
    });

    it("hands the clipboard a promise of the link inside the press, before the link is back", async () => {
      expect.hasAssertions();

      const clipboard = stubClipboard();
      clipboard.write.mockImplementation(async (items) => {
        // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the item the page built
        await (items[0] as FakeClipboardItem).items["text/plain"];
      });
      vi.stubGlobal("ClipboardItem", FakeClipboardItem);
      const answer = held();
      show({ [MINT]: answer.handler });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_copy() }));

      // Inside the click itself: a clipboard write after an await is refused on an iPhone.
      expect(clipboard.write).toHaveBeenCalledTimes(1);

      answer.release(Response.json({ url: LINK }, { status: 201 }));

      await expect(screen.findByText(m.client_link_copied())).resolves.toBeDefined();

      // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- as above
      const item = clipboard.write.mock.calls[0]?.[0][0] as FakeClipboardItem;
      const blob = await item.items["text/plain"];

      await expect(blob?.text()).resolves.toBe(LINK);
      expect(clipboard.writeText).not.toHaveBeenCalled();
    });

    it("mints a new link on every press, one press at a time", async () => {
      expect.hasAssertions();

      stubClipboard();
      const answer = gated(json(201, { url: LINK }));
      const seen = show({ [MINT]: answer.handler });
      const button = await screen.findByRole("button", { name: m.client_link_copy() });
      fireEvent.click(button);
      fireEvent.click(button);
      await pause(50);

      expect(seen.filter(({ key }) => key === MINT)).toHaveLength(1);

      answer.open();
      await screen.findByText(m.client_link_copied());
      fireEvent.click(button);

      await waitFor(() => {
        expect(seen.filter(({ key }) => key === MINT)).toHaveLength(2);
      });
    });

    it("shows the link to copy by hand when there is no clipboard", async () => {
      expect.assertions(3);

      stubClipboard(true);
      show({ [MINT]: json(201, { url: LINK }) });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_copy() }));

      await expect(screen.findByText(m.client_link_manual())).resolves.toBeDefined();
      expect(linkField().value).toBe(LINK);
      expect(screen.queryByText(m.client_link_copied())).toBeNull();
    });

    it("says the link could not be created", async () => {
      expect.assertions(2);

      const clipboard = stubClipboard();
      show({ [MINT]: json(500, { code: "internal", message: "boom" }) });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_copy() }));

      await expect(screen.findByText(m.client_link_failed())).resolves.toBeDefined();
      expect(clipboard.writeText).not.toHaveBeenCalled();
    });

    it("revokes every link after asking, and takes the copied one off the page", async () => {
      expect.hasAssertions();

      stubClipboard();
      const seen = show({ [MINT]: json(201, { url: LINK }), [REVOKE]: empty(204) });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_copy() }));
      await screen.findByText(m.client_link_copied());
      fireEvent.click(screen.getByRole("button", { name: m.client_link_revoke() }));
      const dialog = await screen.findByRole("dialog", { name: m.client_link_revoke_title() });

      expect(within(dialog).getByText(m.client_link_revoke_body())).toBeDefined();
      expect(seen.filter(({ key }) => key === REVOKE)).toHaveLength(0);

      fireEvent.click(within(dialog).getByRole("button", { name: m.client_link_revoke_confirm() }));

      await expect(screen.findByText(m.client_link_revoked())).resolves.toBeDefined();
      expect(seen.filter(({ key }) => key === REVOKE)).toHaveLength(1);
      expect(screen.queryByLabelText(m.client_link_field())).toBeNull();

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
    });

    it("revokes nothing when the dialog is cancelled", async () => {
      expect.hasAssertions();

      const seen = show({ [REVOKE]: empty(204) });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_revoke() }));
      const dialog = await screen.findByRole("dialog", { name: m.client_link_revoke_title() });
      fireEvent.click(within(dialog).getByRole("button", { name: m.common_cancel() }));

      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });

      expect(seen.filter(({ key }) => key === REVOKE)).toHaveLength(0);
    });

    it("keeps the dialog open and says so when the links could not be revoked", async () => {
      expect.assertions(2);

      show({ [REVOKE]: json(500, { code: "internal", message: "boom" }) });
      fireEvent.click(await screen.findByRole("button", { name: m.client_link_revoke() }));
      const dialog = await screen.findByRole("dialog", { name: m.client_link_revoke_title() });
      fireEvent.click(within(dialog).getByRole("button", { name: m.client_link_revoke_confirm() }));

      await expect(within(dialog).findByText(m.client_link_revoke_failed())).resolves.toBeDefined();
      expect(screen.queryByText(m.client_link_revoked())).toBeNull();
    });
  });
});
