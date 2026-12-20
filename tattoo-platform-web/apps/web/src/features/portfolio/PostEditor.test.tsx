import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import { json, stubApi } from "@/testing/stubApi.ts";

import type { Post } from "./portfolioQueries.ts";
import { PostEditor } from "./PostEditor.tsx";

const POST_ID = "3f2a1b0c-9d8e-4f7a-8b6c-5d4e3f2a1b0c";
const MEDIA_ID = "0a1b2c3d-0000-4000-8000-000000000001";
const FINE = "a0000000-0000-4000-8000-000000000001";
const BLACK = "a0000000-0000-4000-8000-000000000002";
const COLOUR = "a0000000-0000-4000-8000-000000000003";
const REALISM = "a0000000-0000-4000-8000-000000000004";
/** Archived since the post was tagged: the console post still lists it, listPublicStyles does not. */
const ARCHIVED = "a0000000-0000-4000-8000-0000000000ff";

const PUBLIC_STYLES = {
  items: [
    { id: FINE, name: "Fine line" },
    { id: BLACK, name: "Blackwork" },
    { id: COLOUR, name: "Colour" },
    { id: REALISM, name: "Realism" },
  ],
};

function post(styleIds: string[]): Post {
  return {
    id: POST_ID,
    state: "draft",
    title: "Rosa",
    caption: "Legenda",
    credit: "Rita",
    artistUserId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
    styleIds,
    media: [
      {
        mediaId: MEDIA_ID,
        alt: "Uma rosa",
        state: "ready",
        width: 800,
        height: 600,
        sources: [{ box: 400, width: 400, height: 300, url: "/api/public/media/demo/rosa/400.jpg" }],
      },
    ],
  };
}

function renderEditor(styleIds: string[]): void {
  function Editor(): ReturnType<typeof PostEditor> {
    return <PostEditor studioSlug="demo" post={post(styleIds)} />;
  }
  renderAsMember("owner", Editor, `/app/portfolio/${POST_ID}`);
}

function styleButton(name: string): HTMLElement {
  return screen.getByRole("button", { name });
}

describe("postEditor style tags", () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("offers the studio's active styles and stops at three, with a hint", async () => {
    expect.hasAssertions();

    stubApi({ "GET /public/studios/demo/styles": json(200, PUBLIC_STYLES) });
    renderEditor([]);
    await screen.findByRole("button", { name: "Fine line" });
    fireEvent.click(styleButton("Fine line"));
    fireEvent.click(styleButton("Blackwork"));

    expect(screen.queryByText(m.post_styles_full())).toBeNull();

    fireEvent.click(styleButton("Colour"));

    expect(styleButton("Realism").hasAttribute("disabled")).toBe(true);
    expect(styleButton("Colour").hasAttribute("disabled")).toBe(false);
    expect(screen.getByText(m.post_styles_full())).toBeDefined();

    fireEvent.click(styleButton("Colour"));

    expect(styleButton("Realism").hasAttribute("disabled")).toBe(false);
  });

  it("drops a tagged style that is no longer listed when saving, and sends the rest", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      "GET /public/studios/demo/styles": json(200, PUBLIC_STYLES),
      [`PATCH /posts/${POST_ID}`]: json(200, post([FINE, BLACK])),
    });
    renderEditor([FINE, ARCHIVED]);
    await screen.findByRole("button", { name: "Fine line" });

    expect(styleButton("Fine line").getAttribute("aria-pressed")).toBe("true");

    fireEvent.click(styleButton("Blackwork"));
    fireEvent.click(await screen.findByRole("button", { name: m.post_save_draft() }));
    await waitFor(() => {
      expect(seen.some((request) => request.key === `PATCH /posts/${POST_ID}`)).toBe(true);
    });
    const patch = seen.find((request) => request.key === `PATCH /posts/${POST_ID}`);

    expect(patch?.body).toMatchObject({ styleIds: [FINE, BLACK] });
  });

  it("leaves the tags out of the save while the list has not loaded", async () => {
    expect.hasAssertions();

    const seen = stubApi({
      "GET /public/studios/demo/styles": json(500, { code: "internal", message: "x" }),
      [`PATCH /posts/${POST_ID}`]: json(200, post([FINE])),
    });
    renderEditor([FINE]);
    fireEvent.click(await screen.findByRole("button", { name: m.post_save_draft() }));
    await waitFor(() => {
      expect(seen.some((request) => request.key === `PATCH /posts/${POST_ID}`)).toBe(true);
    });
    const patch = seen.find((request) => request.key === `PATCH /posts/${POST_ID}`);

    expect(patch?.body).not.toHaveProperty("styleIds");
  });

  it("shows invalid_style as a field error", async () => {
    expect.hasAssertions();

    stubApi({
      "GET /public/studios/demo/styles": json(200, PUBLIC_STYLES),
      [`PATCH /posts/${POST_ID}`]: json(422, { code: "invalid_style", message: "x" }),
    });
    renderEditor([FINE]);
    await screen.findByRole("button", { name: "Fine line" });
    fireEvent.click(await screen.findByRole("button", { name: m.post_save_draft() }));

    await expect(screen.findByText(m.post_error_style())).resolves.toBeDefined();
  });
});
