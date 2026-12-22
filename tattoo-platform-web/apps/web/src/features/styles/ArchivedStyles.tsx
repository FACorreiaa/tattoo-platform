import { useMutation } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useContext } from "react";

import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { actionsButtonId, FocusAfter, groupHeadingId, valueIn } from "./focusAfter.ts";
import type { FocusRequest } from "./focusAfter.ts";
import type { StyleGroup } from "./groupsQueries.ts";
import { restoreStyleGroup } from "./groupsQueries.ts";
import type { Style } from "./stylesQueries.ts";
import { restoreStyle, stylesFailureMessage } from "./stylesQueries.ts";
import { useRefreshStyles } from "./useStyleWrites.ts";

const SECTION_TITLE = "text-xl font-semibold";
const ROW = "flex min-h-11 flex-wrap items-center gap-x-4 gap-y-2 border-b border-border py-2";
const NAME = "min-w-0 flex-1 text-base break-words text-muted-foreground";

/** What "Repor" brings back. */
interface Target {
  kind: "style" | "group";
  id: string;
}

async function restore({ kind, id }: Target): Promise<void> {
  await (kind === "group" ? restoreStyleGroup(id) : restoreStyle(id));
}

/** Where focus goes once it is back: the restored group's heading, or the restored value's actions. */
function restoredFocus({ kind, id }: Target): FocusRequest {
  return kind === "group"
    ? {
        elementId: groupHeadingId(id),
        isShown: ({ items }) => items.some((group) => group.id === id && !group.archived),
      }
    : { elementId: actionsButtonId(id), isShown: (catalogue) => valueIn(catalogue, id)?.archived === false };
}

interface RowProps {
  kind: Target["kind"];
  id: string;
  name: string;
  /** The button's accessible name; without it there is no button. */
  label: string | undefined;
  /** The restore on its way, if one is. */
  pending: Target | undefined;
  onRestore: (target: Target) => void;
}

function ArchivedRow({ kind, id, name, label, pending, onRestore }: RowProps): ReactElement {
  const press = useCallback(() => {
    onRestore({ kind, id });
  }, [id, kind, onRestore]);
  return (
    <li className={ROW}>
      {/* A group stands out from the values: it is in heavier type. */}
      <span className={kind === "group" ? `${NAME} font-semibold` : NAME}>{name}</span>
      {label === undefined ? undefined : (
        <Button
          aria-label={label}
          isPending={pending?.id === id}
          isDisabled={pending !== undefined && pending.id !== id}
          onPress={press}
        >
          {m.styles_restore_short()}
        </Button>
      )}
    </li>
  );
}

interface ArchivedStylesProps {
  studioSlug: string;
  groups: readonly StyleGroup[];
  /** Archived values whose group is active, or that have none. */
  values: readonly Style[];
  canEdit: boolean;
}

/**
 * The archived groups and values, whose names stay reserved. The owner brings one back with "Repor", at
 * the place it had; at a limit the API refuses and the page says there is no room.
 */
function ArchivedStyles({ studioSlug, groups, values, canEdit }: ArchivedStylesProps): ReactElement {
  const refresh = useRefreshStyles(studioSlug);
  const focusAfter = useContext(FocusAfter);
  const write = useMutation({
    mutationFn: restore,
    onSuccess: async (_restored, target) => {
      focusAfter(restoredFocus(target));
      await refresh();
    },
  });
  const { mutate } = write;
  const pending = write.isPending ? write.variables : undefined;
  return (
    <section aria-labelledby="styles-archived" className="flex max-w-(--container-prose) flex-col gap-4">
      <div className="flex flex-col gap-2">
        <h2 id="styles-archived" className={SECTION_TITLE}>
          {m.styles_archived_title()}
        </h2>
        <p className="text-base text-muted-foreground">{m.styles_archived_hint()}</p>
      </div>
      <ul aria-labelledby="styles-archived" className="flex flex-col border-t border-border">
        {groups.map(({ id, name }) => (
          <ArchivedRow
            key={id}
            kind="group"
            id={id}
            name={name}
            label={canEdit ? m.styles_group_restore({ name }) : undefined}
            pending={pending}
            onRestore={mutate}
          />
        ))}
        {values.map(({ id, name }) => (
          <ArchivedRow
            key={id}
            kind="style"
            id={id}
            name={name}
            label={canEdit ? m.styles_restore({ name }) : undefined}
            pending={pending}
            onRestore={mutate}
          />
        ))}
      </ul>
      {write.isError && !isStudioSwitch(write.error) ? (
        <ErrorNote>{stylesFailureMessage(write.error)}</ErrorNote>
      ) : undefined}
    </section>
  );
}

export type { ArchivedStylesProps };
export { ArchivedStyles };
