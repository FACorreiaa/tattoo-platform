import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { AddStyleForm } from "./AddStyleForm.tsx";
import { Arrows } from "./Arrows.tsx";
import { groupHeadingId } from "./focusAfter.ts";
import { GroupActions } from "./GroupActions.tsx";
import type { StyleGroup } from "./groupsQueries.ts";
import { ReorderError } from "./ReorderStatus.tsx";
import { ActiveStyles } from "./StyleList.tsx";
import type { Reorder } from "./useReorder.ts";

const SECTION = "flex max-w-(--container-prose) flex-col gap-4";
const SECTION_TITLE = "min-w-0 flex-1 rounded-sm text-xl font-semibold break-words";

interface GroupSectionProps {
  studioSlug: string;
  group: StyleGroup;
  /** The group's place among the active groups, and how to change it. */
  index: number;
  count: number;
  reorder: Reorder;
  /** The active post groups. */
  postGroups: readonly StyleGroup[];
  canEdit: boolean;
}

/**
 * One group with its values and, for the owner, "Adicionar valor". A post group can be renamed, moved
 * and archived. The photo group (Tipo) can only be renamed, and its values stay in it.
 */
function GroupSection({
  studioSlug,
  group,
  index,
  count,
  reorder,
  postGroups,
  canEdit,
}: GroupSectionProps): ReactElement {
  const isPhoto = group.target === "photo";
  const headingId = groupHeadingId(group.id);
  const targets = useMemo(
    () => (isPhoto ? [] : postGroups.filter(({ id }) => id !== group.id)),
    [group.id, isPhoto, postGroups],
  );
  return (
    <section aria-labelledby={headingId} className={SECTION}>
      <div className="flex flex-wrap items-center gap-2">
        <h2 id={headingId} tabIndex={-1} className={SECTION_TITLE}>
          {group.name}
        </h2>
        {canEdit ? (
          <div className="flex max-w-full shrink-0 flex-wrap gap-2">
            {isPhoto ? undefined : (
              <Arrows
                kind="group"
                id={group.id}
                index={index}
                count={count}
                reorder={reorder}
                upLabel={m.styles_group_up({ name: group.name })}
                downLabel={m.styles_group_down({ name: group.name })}
              />
            )}
            <GroupActions studioSlug={studioSlug} group={group} />
          </div>
        ) : undefined}
      </div>
      {reorder.failedId === group.id ? <ReorderError reorder={reorder} /> : undefined}
      {isPhoto && canEdit ? (
        <p className="text-base text-muted-foreground">{m.styles_group_photo_hint()}</p>
      ) : undefined}
      <ActiveStyles
        studioSlug={studioSlug}
        groupId={group.id}
        values={group.values}
        labelledBy={headingId}
        targets={targets}
        canEdit={canEdit}
      />
      {canEdit ? <AddStyleForm studioSlug={studioSlug} groupId={group.id} /> : undefined}
    </section>
  );
}

export type { GroupSectionProps };
export { GroupSection };
