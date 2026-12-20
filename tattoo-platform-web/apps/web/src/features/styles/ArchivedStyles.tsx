import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { Style } from "./stylesQueries.ts";
import { restoreStyle, stylesFailureMessage } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

const SECTION_TITLE = "text-xl font-semibold";

interface RestoreProps {
  style: Style;
  isPending: boolean;
  isDisabled: boolean;
  onRestore: (styleId: string) => void;
}

function RestoreButton({ style, isPending, isDisabled, onRestore }: RestoreProps): ReactElement {
  const press = useCallback(() => {
    onRestore(style.id);
  }, [onRestore, style.id]);
  return (
    <Button
      aria-label={m.styles_restore({ name: style.name })}
      isPending={isPending}
      isDisabled={isDisabled}
      onPress={press}
    >
      {m.styles_restore_short()}
    </Button>
  );
}

interface ArchivedStylesProps {
  studioSlug: string;
  archived: readonly Style[];
  canEdit: boolean;
}

/**
 * The archived styles, whose names stay reserved. The owner brings one back with "Repor", at the place it
 * had; with 40 active already the API refuses and the page says there is no room.
 */
function ArchivedStyles({ studioSlug, archived, canEdit }: ArchivedStylesProps): ReactElement {
  const refresh = useRefreshStyles(studioSlug);
  const restore = useMutation({ mutationFn: restoreStyle, onSuccess: refresh });
  const { mutate } = restore;
  return (
    <section aria-labelledby="styles-archived" className="flex max-w-(--container-prose) flex-col gap-4">
      <div className="flex flex-col gap-2">
        <h2 id="styles-archived" className={SECTION_TITLE}>
          {m.styles_archived_title()}
        </h2>
        <p className="text-base text-muted-foreground">{m.styles_archived_hint()}</p>
      </div>
      <ul aria-labelledby="styles-archived" className="flex flex-col border-t border-border">
        {archived.map((style) => (
          <li
            key={style.id}
            className="flex min-h-11 flex-wrap items-center gap-x-4 gap-y-2 border-b border-border py-2"
          >
            <span className="min-w-0 flex-1 text-base break-words text-muted-foreground">{style.name}</span>
            {canEdit ? (
              <RestoreButton
                style={style}
                isPending={restore.isPending && restore.variables === style.id}
                isDisabled={restore.isPending && restore.variables !== style.id}
                onRestore={mutate}
              />
            ) : undefined}
          </li>
        ))}
      </ul>
      {restore.isError && !isStudioSwitch(restore.error) ? (
        <ErrorNote>{stylesFailureMessage(restore.error)}</ErrorNote>
      ) : undefined}
    </section>
  );
}

export type { ArchivedStylesProps };
export { ArchivedStyles };
