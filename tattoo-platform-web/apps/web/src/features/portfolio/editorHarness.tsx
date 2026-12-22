import { fireEvent, screen, waitFor } from "@testing-library/react";
import { expect } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderAsMember } from "@/testing/session.tsx";
import type { stubApi } from "@/testing/stubApi.ts";

import type { Post } from "./portfolioQueries.ts";
import { PostEditor } from "./PostEditor.tsx";

// The post editor as its tests mount and save it.

const POST_ID = "3f2a1b0c-9d8e-4f7a-8b6c-5d4e3f2a1b0c";
const FIRST = "0a1b2c3d-0000-4000-8000-000000000001";
const SECOND = "0a1b2c3d-0000-4000-8000-000000000002";
const GROUPS = "GET /style-groups";
const PATCH = `PATCH /posts/${POST_ID}`;

function image(mediaId: string, photoStyleId?: string): Post["media"][number] {
  return {
    mediaId,
    alt: "Uma rosa",
    state: "ready",
    width: 800,
    height: 600,
    sources: [{ box: 400, width: 400, height: 300, url: "/api/public/media/demo/rosa/400.jpg" }],
    ...(photoStyleId === undefined ? {} : { photoStyleId }),
  };
}

function post(styleIds: string[], media = [image(FIRST), image(SECOND)]): Post {
  return {
    id: POST_ID,
    state: "draft",
    title: "Rosa",
    caption: "Legenda",
    credit: "Rita",
    artistUserId: "7e6a09bb-d4bd-4bf7-8d18-075bc5e5c6fa",
    styleIds,
    media,
  };
}

function renderEditor(saved: Post): void {
  function Editor(): ReturnType<typeof PostEditor> {
    return <PostEditor studioSlug="demo" post={saved} />;
  }
  renderAsMember("owner", Editor, `/app/portfolio/${POST_ID}`);
}

function typeSelect(number: number): HTMLSelectElement {
  return screen.getByRole("combobox", { name: m.post_image_type_label({ number }) });
}

/** Saves the draft and answers with the body that was sent. */
async function save(seen: ReturnType<typeof stubApi>): Promise<unknown> {
  fireEvent.click(screen.getByRole("button", { name: m.post_save_draft() }));
  await waitFor(() => {
    expect(seen.some((request) => request.key === PATCH)).toBe(true);
  });
  return seen.find((request) => request.key === PATCH)?.body;
}

export { FIRST, GROUPS, image, PATCH, post, POST_ID, renderEditor, save, SECOND, typeSelect };
