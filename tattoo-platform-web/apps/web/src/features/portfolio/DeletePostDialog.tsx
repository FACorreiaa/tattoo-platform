import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { deletePost, portfolioFailureMessage, postQuery, postsKey } from "./portfolioQueries.ts";

interface DeletePostDialogProps {
  studioSlug: string;
  postId: string;
}

function ConfirmDelete({ studioSlug, postId, close }: DeletePostDialogProps & { close: () => void }): ReactElement {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const remove = useMutation({
    mutationFn: () => deletePost(postId),
    onSuccess: async () => {
      // The editor's own query goes first, so nothing asks for the post again on the way out.
      queryClient.removeQueries({ queryKey: postQuery(studioSlug, postId).queryKey });
      void queryClient.invalidateQueries({ queryKey: [...postsKey(studioSlug), "list"] });
      close();
      await navigate({ to: "/app/portfolio" });
    },
  });
  const { mutate } = remove;
  const confirm = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.post_delete_body()}</p>
      {remove.isError && !isStudioSwitch(remove.error) ? (
        <ErrorNote>{portfolioFailureMessage(remove.error, () => m.post_delete_failed())}</ErrorNote>
      ) : undefined}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.common_cancel()}
        </Button>
        <Button variant="primary" isPending={remove.isPending} onPress={confirm}>
          {m.post_delete_confirm()}
        </Button>
      </div>
    </>
  );
}

/**
 * "Eliminar publicação", a quiet button under the editor's actions, then a dialog that asks first. The post
 * goes with its images and their files; the editor then returns to the list.
 */
function DeletePostDialog({ studioSlug, postId }: DeletePostDialogProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConfirmDelete studioSlug={studioSlug} postId={postId} close={close} />,
    [postId, studioSlug],
  );
  const trigger = useMemo(() => <Button>{m.post_delete()}</Button>, []);
  return (
    <ModalDialog title={m.post_delete_title()} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export type { DeletePostDialogProps };
export { DeletePostDialog };
