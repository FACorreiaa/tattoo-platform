import { cleanup, screen } from "@testing-library/react";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vite-plus/test";

import { m } from "@/paraglide/messages.js";
import { renderRoutes } from "@/testing/renderRoutes.tsx";

import type { PostState } from "./portfolioQueries.ts";
import { PostActions } from "./PostActions.tsx";
import { problems } from "./postForm.ts";
import type { PostSave } from "./usePostSave.ts";

const POST_ID = "3f2a1b0c-9d8e-4f7a-8b6c-5d4e3f2a1b0c";
const READY = { canSave: true, allReady: true };
const SAVE: PostSave = {
  act: vi.fn<PostSave["act"]>(),
  errors: {},
  note: undefined,
  pending: undefined,
  formError: undefined,
  creditRequired: true,
};
/** The saved post for each state, built once so the props stay stable. */
const SAVED: Record<PostState, { id: string; state: PostState }> = {
  draft: { id: POST_ID, state: "draft" },
  published: { id: POST_ID, state: "published" },
  unpublished: { id: POST_ID, state: "unpublished" },
};

/** The actions of a post in `state` (a new one when undefined), every image ready, the credit missing or not. */
function show(state: PostState | undefined, creditMissing: boolean): void {
  const saved = state === undefined ? undefined : SAVED[state];
  function Actions(): ReactElement {
    return (
      <PostActions
        studioSlug="demo"
        saved={saved}
        readiness={READY}
        hasImages
        creditMissing={creditMissing}
        save={SAVE}
      />
    );
  }
  renderRoutes({ "/app/portfolio/$postId": Actions }, `/app/portfolio/${POST_ID}`);
}

describe(PostActions, () => {
  afterEach(cleanup);

  it.each<PostState | undefined>([undefined, "draft", "unpublished"])(
    "keeps Publicar disabled for a guest with no credit, and says why (%s)",
    async (state) => {
      expect.assertions(3);

      show(state, true);
      const publish = await screen.findByRole("button", { name: m.post_publish() });

      expect(publish.hasAttribute("disabled")).toBe(true);
      expect(screen.getByText(m.post_credit_required())).toBeDefined();
      expect(screen.getByRole("button", { name: m.post_save_draft() }).hasAttribute("disabled")).toBe(false);
    },
  );

  it("keeps a published guest post's changes from saving without a credit", async () => {
    expect.assertions(2);

    show("published", true);
    const saveChanges = await screen.findByRole("button", { name: m.post_save_changes() });

    expect(saveChanges.hasAttribute("disabled")).toBe(true);
    expect(screen.getByRole("button", { name: m.post_unpublish() }).hasAttribute("disabled")).toBe(false);
  });

  it("lets Publicar go once the credit is there", async () => {
    expect.assertions(2);

    show("draft", false);
    const publish = await screen.findByRole("button", { name: m.post_publish() });

    expect(publish.hasAttribute("disabled")).toBe(false);
    expect(screen.queryByText(m.post_credit_required())).toBeNull();
  });
});

describe(problems, () => {
  const fields = { title: "", caption: "", credit: "  ", media: [{ mediaId: POST_ID, alt: "" }] };

  it("asks a guest for the credit before publishing, never before a draft", () => {
    expect.assertions(3);

    expect(problems(fields, { creditRequired: true, publishing: true }).credit).toBe(m.post_credit_required());
    expect(problems(fields, { creditRequired: true, publishing: false }).credit).toBeUndefined();
    expect(problems(fields, { creditRequired: false, publishing: true }).credit).toBeUndefined();
  });
});
