import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import type { Routes, SeenRequest } from "@/testing/stubApi.ts";
import { empty, json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { InstagramCard } from "./InstagramCard.tsx";

const OK = 200;
const CONFLICT = 409;
const SERVER_ERROR = 500;
const SETTLE_MS = 20;
const AFTER_RETRY = { timeout: 3000 };
const READ = "GET /studio/instagram";
const START = "POST /studio/instagram/connect";
const DISCONNECT = "DELETE /studio/instagram";
const ACTIVE = { status: "active", username: "tinta" };

function Page(): ReactElement {
  return <InstagramCard studioSlug="demo" />;
}

function open(connection: unknown, address = "/app/studio", routes: Routes = {}): SeenRequest[] {
  const seen = stubApi({ [READ]: json(OK, connection), ...routes });
  renderAsMember("owner", Page, address);
  return seen;
}

async function heading(): Promise<HTMLElement> {
  const found = await screen.findByRole("heading", { name: m.instagram_title() });
  return found;
}

describe(InstagramCard, () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("shows nothing where there is no Instagram", async () => {
    expect.hasAssertions();

    const seen = open({ status: "off" });
    await waitFor(() => {
      expect(seen).toHaveLength(1);
    });
    await pause(SETTLE_MS);

    expect(screen.queryByRole("heading")).toBeNull();
  });

  it("says what it is for, and goes to Instagram", async () => {
    expect.hasAssertions();

    const leave = vi.fn<(url: string | URL) => void>();
    vi.spyOn(globalThis.location, "assign").mockImplementation((url) => {
      leave(url);
    });
    open({ status: "none" }, "/app/studio", { [START]: json(OK, { url: "https://instagram.example/ask" }) });

    await expect(screen.findByText(m.instagram_lead())).resolves.toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: m.instagram_connect() }));
    await waitFor(() => {
      expect(leave).toHaveBeenCalledWith("https://instagram.example/ask");
    });
  });

  it.each([
    ["connected", ACTIVE, m.instagram_said_connected()],
    ["denied", { status: "none" }, m.instagram_said_denied()],
    ["permission", { status: "none" }, m.instagram_said_permission()],
    ["failed", ACTIVE, m.instagram_said_failed()],
  ])("says what came of connecting (%s), at the card", async (outcome, connection, text) => {
    expect.assertions(2);

    open(connection, `/app/studio?instagram=${outcome}`);

    await expect(screen.findByText(text)).resolves.toBeDefined();
    expect(document.activeElement).toBe(await heading());
  });

  it("does not say that it is connected when it is not", async () => {
    expect.assertions(1);

    open({ status: "none" }, "/app/studio?instagram=connected");
    await screen.findByText(m.instagram_lead());

    expect(screen.queryByText(m.instagram_said_connected())).toBeNull();
  });

  it("says whose account it is, and disconnects after saying what stays", async () => {
    expect.assertions(5);

    const seen = open(ACTIVE, "/app/studio", { [DISCONNECT]: empty() });

    await expect(screen.findByText(m.instagram_account({ account: "@tinta" }))).resolves.toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: m.instagram_disconnect() }));
    const dialog = await screen.findByRole("dialog", { name: m.instagram_disconnect_title() });

    expect(within(dialog).getByText(m.instagram_disconnect_posts())).toBeDefined();

    fireEvent.click(within(dialog).getByRole("button", { name: m.instagram_disconnect() }));

    await expect(screen.findByText(m.instagram_said_disconnected())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.instagram_connect() })).toBeDefined();
    expect(seen.filter(({ key }) => key === DISCONNECT)).toHaveLength(1);
  });

  it("offers to connect again when the access is over", async () => {
    expect.assertions(3);

    open({ ...ACTIVE, status: "needs_reauth" });

    await expect(screen.findByText(m.instagram_broken())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.instagram_reconnect() })).toBeDefined();
    expect(screen.getByRole("button", { name: m.instagram_disconnect() })).toBeDefined();
  });

  it("goes away when connecting is refused because there is none any more", async () => {
    expect.hasAssertions();

    open({ status: "none" }, "/app/studio", {
      [READ]: onceThen(json(OK, { status: "none" }), json(OK, { status: "off" })),
      [START]: json(CONFLICT, { code: "instagram_off", message: "" }),
    });
    fireEvent.click(await screen.findByRole("button", { name: m.instagram_connect() }));

    await waitFor(() => {
      expect(screen.queryByRole("heading")).toBeNull();
    });
  });

  it("says that it could not be read only to who came for it, and asks again", async () => {
    expect.assertions(3);

    const failure = json(SERVER_ERROR, {});
    const retried = onceThen(failure, json(OK, ACTIVE));
    open(ACTIVE, "/app/studio#instagram", { [READ]: onceThen(failure, retried) });

    await expect(screen.findByText(m.instagram_failed(), {}, AFTER_RETRY)).resolves.toBeDefined();

    fireEvent.click(screen.getByRole("button", { name: m.common_retry() }));

    await expect(screen.findByText(m.instagram_account({ account: "@tinta" }))).resolves.toBeDefined();
    expect(document.activeElement).toBe(await heading());
  });
});
