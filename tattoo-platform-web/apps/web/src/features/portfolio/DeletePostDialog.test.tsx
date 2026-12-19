import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";
import { empty, json, stubApi } from "@/testing/stubApi.ts";

import { DeletePostDialog } from "./DeletePostDialog.tsx";

const POST_ID = "3f2a1b0c-9d8e-4f7a-8b6c-5d4e3f2a1b0c";

function Editor(): ReactElement {
  return <DeletePostDialog studioSlug="demo" postId={POST_ID} />;
}

function List(): ReactElement {
  return <p>the list</p>;
}

function show(): ReturnType<typeof renderRoutes> {
  return renderRoutes({ "/app/portfolio/$postId": Editor, "/app/portfolio": List }, `/app/portfolio/${POST_ID}`);
}

describe(DeletePostDialog, () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  it("asks first, then deletes the post and goes back to the list", async () => {
    expect.assertions(3);

    const seen = stubApi({ [`DELETE /posts/${POST_ID}`]: empty() });
    const { pathname } = show();

    fireEvent.click(await screen.findByRole("button", { name: m.post_delete() }));
    const dialog = await screen.findByRole("dialog", { name: m.post_delete_title() });

    expect(seen).toHaveLength(0);

    fireEvent.click(within(dialog).getByRole("button", { name: m.post_delete_confirm() }));
    await screen.findByText("the list");

    expect(seen.map(({ key }) => key)).toStrictEqual([`DELETE /posts/${POST_ID}`]);
    expect(pathname()).toBe("/app/portfolio");
  });

  it("deletes nothing when cancelled, and closes with its labelled close button", async () => {
    expect.assertions(2);

    const seen = stubApi({});
    show();

    fireEvent.click(await screen.findByRole("button", { name: m.post_delete() }));
    fireEvent.click(await screen.findByRole("button", { name: m.common_cancel() }));
    fireEvent.click(await screen.findByRole("button", { name: m.post_delete() }));
    fireEvent.click(await screen.findByRole("button", { name: m.common_close() }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    expect(seen).toHaveLength(0);
  });

  it("says why when the delete is refused, and stays", async () => {
    expect.assertions(2);

    stubApi({ [`DELETE /posts/${POST_ID}`]: json(403, { code: "not_post_artist", message: "x" }) });
    const { pathname } = show();

    fireEvent.click(await screen.findByRole("button", { name: m.post_delete() }));
    fireEvent.click(await screen.findByRole("button", { name: m.post_delete_confirm() }));

    await expect(screen.findByText(m.post_error_not_artist())).resolves.toBeDefined();
    expect(pathname()).toBe(`/app/portfolio/${POST_ID}`);
  });
});
