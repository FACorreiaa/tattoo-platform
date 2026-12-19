import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { codeOf, isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import type { Post, PostFields } from "./portfolioQueries.ts";
import {
  createPost,
  portfolioFailureMessage,
  postQuery,
  postsKey,
  setPublished,
  updatePost,
} from "./portfolioQueries.ts";
import type { PostAction, PostErrors, PostNote } from "./postForm.ts";
import { FIELD_OF_CODE, problems } from "./postForm.ts";

interface PostSaveOptions {
  studioSlug: string;
  /** The saved post; a new one is created when undefined. */
  post: Post | undefined;
  /** The body as it stands now, read when an action starts. */
  fields: () => PostFields;
  onCreated: ((post: Post, note: PostNote) => void) | undefined;
  initialNote: PostNote | undefined;
}

interface PostSave {
  act: (action: PostAction) => void;
  errors: PostErrors;
  note: PostNote | undefined;
  /** The action on its way, for its button's spinner. */
  pending: PostAction | undefined;
  /** A refusal no field owns, in words. */
  formError: string | undefined;
}

/** Runs one action against the API: create, or update then (un)publish. */
async function perform(
  post: Post | undefined,
  action: PostAction,
  body: PostFields,
): Promise<{ saved: Post; note: PostNote }> {
  if (post === undefined) {
    const publish = action === "publish";
    return { saved: await createPost(body, publish), note: publish ? "published" : "saved" };
  }
  if (action === "unpublish") {
    return { saved: await setPublished(post.id, false), note: "unpublished" };
  }
  const updated = await updatePost(post.id, body);
  if (action === "publish") {
    return { saved: await setPublished(post.id, true), note: "published" };
  }
  return { saved: updated, note: action === "save" ? "changes" : "saved" };
}

/**
 * The editor's actions: checks what the browser can, sends the post, and says what happened: a field's
 * refusal under that field, any other below the buttons, success as a note. A new post moves to its own
 * address through `onCreated`.
 */
function usePostSave({ studioSlug, post, fields, onCreated, initialNote }: PostSaveOptions): PostSave {
  const queryClient = useQueryClient();
  const [errors, setErrors] = useState<PostErrors>({});
  const [note, setNote] = useState<PostNote | undefined>(initialNote);
  const run = useMutation({
    mutationFn: (action: PostAction) => perform(post, action, fields()),
    onSuccess: async ({ saved, note: done }) => {
      queryClient.setQueryData(postQuery(studioSlug, saved.id).queryKey, saved);
      await queryClient.invalidateQueries({ queryKey: [...postsKey(studioSlug), "list"] });
      if (post === undefined) {
        onCreated?.(saved, done);
      } else {
        setNote(done);
      }
    },
    onError: (error) => {
      const field = FIELD_OF_CODE[codeOf(error) ?? ""];
      if (field !== undefined) {
        setErrors({ [field]: portfolioFailureMessage(error, m.post_save_failed) });
      }
    },
  });
  useRecheckWhenLost(run.error);
  const { isPending, mutate, reset } = run;
  const act = useCallback(
    (action: PostAction) => {
      if (isPending) {
        return;
      }
      setNote(undefined);
      reset();
      const found = action === "unpublish" ? {} : problems(fields());
      setErrors(found);
      if (Object.keys(found).length === 0) {
        mutate(action);
      }
    },
    [fields, isPending, mutate, reset],
  );
  const owned = FIELD_OF_CODE[codeOf(run.error) ?? ""] !== undefined;
  const formError =
    run.isError && !isStudioSwitch(run.error) && !owned
      ? portfolioFailureMessage(run.error, m.post_save_failed)
      : undefined;
  return { act, errors, note, pending: isPending ? run.variables : undefined, formError };
}

export type { PostSave, PostSaveOptions };
export { usePostSave };
