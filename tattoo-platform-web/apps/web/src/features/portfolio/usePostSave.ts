import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useState } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { standing, useActiveSession } from "@/features/session/activeSession.ts";
import { styleGroupsKey } from "@/features/styles/groupsQueries.ts";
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
  /** The caller is a guest, whose public post shows their credit: publishing needs one (ruling 9 with P1). */
  creditRequired: boolean;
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
/** The API's refusal of a field, in words: a guest's empty credit is asked for, not called too long. */
function fieldMessage(error: unknown, credit: string): string {
  return codeOf(error) === "invalid_credit" && credit.trim() === ""
    ? m.post_credit_required()
    : portfolioFailureMessage(error, m.post_save_failed);
}

/** The refusals that mean the groups on screen are out of date: reading them again shows what changed. */
const STALE_TAGS = new Set(["invalid_style", "invalid_photo_style"]);

function usePostSave({ studioSlug, post, fields, onCreated, initialNote }: PostSaveOptions): PostSave {
  const creditRequired = standing(useActiveSession()).role === "guest";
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
      if (STALE_TAGS.has(codeOf(error) ?? "")) {
        void queryClient.invalidateQueries({ queryKey: styleGroupsKey(studioSlug) });
      }
      const field = FIELD_OF_CODE[codeOf(error) ?? ""];
      if (field !== undefined) {
        setErrors({ [field]: fieldMessage(error, fields().credit) });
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
      const publishing = action === "publish" || (action === "save" && post?.state === "published");
      const found = action === "unpublish" ? {} : problems(fields(), { creditRequired, publishing });
      setErrors(found);
      if (Object.keys(found).length === 0) {
        mutate(action);
      }
    },
    [creditRequired, fields, isPending, mutate, post?.state, reset],
  );
  const owned = FIELD_OF_CODE[codeOf(run.error) ?? ""] !== undefined;
  const formError =
    run.isError && !isStudioSwitch(run.error) && !owned
      ? portfolioFailureMessage(run.error, m.post_save_failed)
      : undefined;
  return { act, errors, note, pending: isPending ? run.variables : undefined, formError, creditRequired };
}

export type { PostSave, PostSaveOptions };
export { usePostSave };
