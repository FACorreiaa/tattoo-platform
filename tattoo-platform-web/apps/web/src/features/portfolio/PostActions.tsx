import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { DeletePostDialog } from "./DeletePostDialog.tsx";
import type { PostState } from "./portfolioQueries.ts";
import type { PostAction, Readiness } from "./postForm.ts";
import { NOTE_TEXTS } from "./postForm.ts";
import type { PostSave } from "./usePostSave.ts";

interface PostActionsProps {
  studioSlug: string;
  /** The saved post's id and state; undefined for a new post. */
  saved: { id: string; state: PostState } | undefined;
  readiness: Readiness;
  /** Whether there is any image at all, to say why the buttons wait. */
  hasImages: boolean;
  /** A guest with no credit: publishing, or saving a published post, waits for one (ruling 9 with P1). */
  creditMissing: boolean;
  save: PostSave;
}

function useAct(act: (action: PostAction) => void, action: PostAction): () => void {
  return useCallback(() => {
    act(action);
  }, [act, action]);
}

/** The note after an action, with a link to the post's public page once it is published. */
function SavedNote({
  studioSlug,
  save,
  postId,
}: {
  studioSlug: string;
  save: PostSave;
  postId: string | undefined;
}): ReactElement | undefined {
  const params = useMemo(() => ({ slug: studioSlug, postId: postId ?? "" }), [postId, studioSlug]);
  if (save.note === undefined) {
    return undefined;
  }
  return (
    <output className="flex flex-wrap items-center gap-x-4 text-base text-foreground">
      {NOTE_TEXTS[save.note]()}
      {save.note === "published" && postId !== undefined && (
        <Link
          to="/$slug/p/$postId"
          params={params}
          className="inline-flex min-h-11 items-center text-primary-text underline underline-offset-4"
        >
          {m.post_view_public()}
        </Link>
      )}
    </output>
  );
}

/** Why the buttons wait: for uploads to finish or failed images to go, for a guest's credit, or for every image to be ready. */
function hintFor({ canSave, allReady }: Readiness, hasImages: boolean, creditMissing: boolean): string | undefined {
  if (hasImages && !canSave) {
    return m.media_wait_or_remove();
  }
  if (creditMissing) {
    return m.post_credit_required();
  }
  return canSave && !allReady ? m.post_publish_waiting() : undefined;
}

/**
 * One primary action per view: "Publicar" for a draft (with "Guardar rascunho" beside it), "Guardar
 * alterações" once published (with "Retirar da página"). Publishing waits until every image is ready, and
 * the line under the buttons says why while it waits. A saved post can also be deleted, apart from the
 * rest and only after a confirm.
 */
function PostActions({ studioSlug, saved, readiness, hasImages, creditMissing, save }: PostActionsProps): ReactElement {
  const { act, pending, formError } = save;
  const draft = useAct(act, "draft");
  const publish = useAct(act, "publish");
  const saveChanges = useAct(act, "save");
  const unpublish = useAct(act, "unpublish");
  const { canSave, allReady } = readiness;
  const canPublish = allReady && !creditMissing;
  const hint = hintFor(readiness, hasImages, creditMissing);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap gap-3">
        {saved?.state === "published" ? (
          <>
            <Button variant="primary" isDisabled={!canPublish} isPending={pending === "save"} onPress={saveChanges}>
              {m.post_save_changes()}
            </Button>
            <Button isPending={pending === "unpublish"} onPress={unpublish}>
              {m.post_unpublish()}
            </Button>
          </>
        ) : (
          <>
            <Button variant="primary" isDisabled={!canPublish} isPending={pending === "publish"} onPress={publish}>
              {m.post_publish()}
            </Button>
            <Button isDisabled={!canSave} isPending={pending === "draft"} onPress={draft}>
              {m.post_save_draft()}
            </Button>
          </>
        )}
      </div>
      {hint !== undefined && <p className="text-sm text-muted-foreground">{hint}</p>}
      {formError !== undefined && <ErrorNote>{formError}</ErrorNote>}
      <SavedNote studioSlug={studioSlug} save={save} postId={saved?.id} />
      {saved !== undefined && (
        <div className="border-t border-border pt-6">
          <DeletePostDialog studioSlug={studioSlug} postId={saved.id} />
        </div>
      )}
    </div>
  );
}

export type { PostActionsProps };
export { PostActions };
