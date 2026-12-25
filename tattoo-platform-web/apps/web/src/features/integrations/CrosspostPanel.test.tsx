import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { FIRST, post, POST_ID, SECOND } from "@/features/portfolio/editorHarness.tsx";
import type { Post } from "@/features/portfolio/portfolioQueries.ts";
import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import type { Handler, SeenRequest } from "@/testing/stubApi.ts";
import { json, onceThen, pause, stubApi } from "@/testing/stubApi.ts";

import { CrosspostPanel } from "./CrosspostPanel.tsx";
import type { Crosspost, CrosspostView } from "./instagramQueries.ts";

const OK = 200;
const ACCEPTED = 202;
const CONFLICT = 409;
const SETTLE_MS = 20;
const READ = `GET /posts/${POST_ID}/instagram`;
const SEND = `POST /posts/${POST_ID}/instagram`;
const PUBLISHED: Post = { ...post([]), state: "published" };
const READY: CrosspostView = { connection: { status: "active", username: "tinta" }, shape: { width: 4, height: 5 } };
const PERMALINK = "https://www.instagram.com/p/abc/";

function sent(state: Crosspost["state"], more: Partial<Crosspost> = {}): CrosspostView {
  return { ...READY, crosspost: { state, requestedAt: "2027-01-04T10:05:00Z", ...more } };
}

function open(
  view: CrosspostView,
  { of = PUBLISHED, send, read }: { of?: Post; send?: Handler; read?: Handler } = {},
): SeenRequest[] {
  const seen: SeenRequest[] = stubApi({
    [READ]: read ?? json(OK, view),
    [SEND]: send ?? json(ACCEPTED, sent("sending")),
  });
  function Page(): ReactElement {
    return <CrosspostPanel studioSlug="demo" post={of} />;
  }
  renderAsMember("owner", Page, `/app/portfolio/${POST_ID}`);
  return seen;
}

async function press(name: string): Promise<void> {
  fireEvent.click(await screen.findByRole("button", { name }));
}

function sends(seen: readonly SeenRequest[]): unknown[] {
  return seen.filter(({ key }) => key === SEND).map(({ body }) => body);
}

describe(CrosspostPanel, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("shows every photo as Instagram crops it, and sends a caption of its own", async () => {
    expect.assertions(5);

    const seen = open(READY);
    await press(m.instagram_publish());
    const photos = within(screen.getByRole("list", { name: m.instagram_preview() })).getAllByRole("img");

    expect(photos.map((photo) => photo.style.aspectRatio)).toStrictEqual(["4 / 5", "4 / 5"]);
    expect(screen.getByText(m.instagram_goes_to({ account: "@tinta" }))).toBeDefined();

    const caption = screen.getByLabelText<HTMLTextAreaElement>(m.instagram_caption_label());

    expect(caption.value).toBe("Legenda");

    fireEvent.change(caption, { target: { value: "Só aqui" } });
    await press(m.instagram_send());

    await expect(screen.findByText(m.instagram_sending())).resolves.toBeDefined();
    expect(sends(seen)).toStrictEqual([{ caption: "Só aqui" }]);
  });

  it("goes back to one button, with the focus on the heading", async () => {
    expect.assertions(3);

    const seen = open(READY);
    await press(m.instagram_publish());
    await press(m.common_cancel());

    await expect(screen.findByRole("button", { name: m.instagram_publish() })).resolves.toBeDefined();
    expect(document.activeElement).toBe(screen.getByRole("heading", { name: m.instagram_title() }));
    expect(sends(seen)).toStrictEqual([]);
  });

  it("does not send a caption that is too long", async () => {
    expect.assertions(2);

    open(READY);
    await press(m.instagram_publish());
    fireEvent.change(screen.getByLabelText(m.instagram_caption_label()), { target: { value: "é".repeat(2201) } });

    expect(screen.getByText(m.instagram_error_caption())).toBeDefined();
    expect(screen.getByRole<HTMLButtonElement>("button", { name: m.instagram_send() }).disabled).toBe(true);
  });

  it("offers no second time once it is there, and links to it", async () => {
    expect.assertions(4);

    open(sent("published", { permalink: PERMALINK }));

    await expect(screen.findByText(m.instagram_published())).resolves.toBeDefined();
    expect(screen.getByRole("link", { name: m.instagram_view() }).getAttribute("href")).toBe(PERMALINK);
    expect(screen.getByText(m.instagram_stays())).toBeDefined();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says that it is there on a post that was taken off the page", async () => {
    expect.assertions(1);

    open(sent("published"), { of: { ...PUBLISHED, state: "unpublished" } });

    await expect(screen.findByText(m.instagram_published())).resolves.toBeDefined();
  });

  it("only asks about one that nobody knows of, without the form", async () => {
    expect.assertions(3);

    const seen = open(sent("failed", { errorCode: "check_instagram" }));

    await expect(screen.findByText(m.instagram_failed_check())).resolves.toBeDefined();
    expect(screen.queryByRole("button", { name: m.instagram_publish() })).toBeNull();

    await press(m.instagram_check());
    await screen.findByText(m.instagram_sending());

    expect(sends(seen)).toHaveLength(1);
  });

  it("says why it was not published, and lets it be sent again", async () => {
    expect.assertions(2);

    open(sent("failed", { errorCode: "photo" }));

    await expect(screen.findByText(m.instagram_failed_photo())).resolves.toBeDefined();
    expect(screen.getByRole("button", { name: m.instagram_publish() })).toBeDefined();
  });

  it.each([
    ["aspect_unsupported", FIRST, m.instagram_problem_shape({ number: 1 })],
    ["aspect_mixed", SECOND, m.instagram_problem_mixed({ number: 2 })],
  ] as const)("says at once which photo does not fit (%s)", async (code, mediaId, text) => {
    expect.assertions(2);

    open({ connection: READY.connection, problem: { code, mediaId } });

    await expect(screen.findByText(text)).resolves.toBeDefined();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it.each([
    ["none", m.instagram_connect()],
    ["needs_reauth", m.instagram_reconnect()],
  ] as const)("sends the owner to the studio page when it is not connected (%s)", async (status, name) => {
    expect.assertions(1);

    open({ ...READY, connection: { status } });
    const link = await screen.findByRole("link", { name });

    expect(link.getAttribute("href")).toBe("/app/studio#instagram");
  });

  it("shows the post as it is now when it was sent meanwhile", async () => {
    expect.hasAssertions();

    const after = json(OK, sent("published"));
    open(READY, {
      read: onceThen(json(OK, READY), after),
      send: json(CONFLICT, { code: "already_crossposted", message: "" }),
    });
    await press(m.instagram_publish());
    await press(m.instagram_send());

    await waitFor(() => {
      expect(screen.queryByRole("button")).toBeNull();
    });

    expect(screen.getByText(m.instagram_published())).toBeDefined();
  });

  it("shows nothing where there is no Instagram, and asks nothing about a draft", async () => {
    expect.hasAssertions();

    const seen = open({ connection: { status: "off" } });
    await waitFor(() => {
      expect(seen).toHaveLength(1);
    });
    await pause(SETTLE_MS);

    expect(screen.queryByRole("heading")).toBeNull();

    cleanup();
    const again = open(READY, { of: post([]) });
    await pause(SETTLE_MS);

    expect(again).toStrictEqual([]);
  });
});
