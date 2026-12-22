import type { ReactElement } from "react";
import { useMemo } from "react";

import { m } from "@/paraglide/messages.js";

import { AddStyleForm } from "./AddStyleForm.tsx";
import { Arrows } from "./Arrows.tsx";
import { ArchiveGroup, RenameGroup } from "./GroupDialogs.tsx";
import type { StyleGroup } from "./groupsQueries.ts";
import { ActiveStyles } from "./StyleList.tsx";
import type { Style } from "./stylesQueries.ts";
import type { Reorder } from "./useReorder.ts";

const SECTION = "flex max-w-(--container-prose) flex-col gap-4";
const SECTION_TITLE = "min-w-0 flex-1 text-xl font-semibold break-words";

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
  onMoved: (styleId: string) => void;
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
  onMoved,
}: GroupSectionProps): ReactElement {
  const isPhoto = group.target === "photo";
  const headingId = `group-${group.id}`;
  const targets = useMemo(
    () => (isPhoto ? [] : postGroups.filter(({ id }) => id !== group.id)),
    [group.id, isPhoto, postGroups],
  );
  return (
    <section aria-labelledby={headingId} className={SECTION}>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <h2 id={headingId} className={SECTION_TITLE}>
          {group.name}
        </h2>
        {canEdit ? (
          <div className="flex flex-wrap gap-2">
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
            <RenameGroup studioSlug={studioSlug} group={group} />
            {isPhoto ? undefined : <ArchiveGroup studioSlug={studioSlug} group={group} />}
          </div>
        ) : undefined}
      </div>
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
        onMoved={onMoved}
      />
      {canEdit ? <AddStyleForm studioSlug={studioSlug} groupId={group.id} /> : undefined}
    </section>
  );
}

interface UngroupedSectionProps {
  studioSlug: string;
  values: readonly Style[];
  postGroups: readonly StyleGroup[];
  canEdit: boolean;
  onMoved: (styleId: string) => void;
}

/** "Sem grupo": the values that belong to none, waiting to be moved into one. None are added here. */
function UngroupedSection({ studioSlug, values, postGroups, canEdit, onMoved }: UngroupedSectionProps): ReactElement {
  return (
    <section aria-labelledby="styles-ungrouped" className={SECTION}>
      <h2 id="styles-ungrouped" className={SECTION_TITLE}>
        {m.styles_ungrouped()}
      </h2>
      <ActiveStyles
        studioSlug={studioSlug}
        groupId={undefined}
        values={values}
        labelledBy="styles-ungrouped"
        targets={postGroups}
        canEdit={canEdit}
        onMoved={onMoved}
      />
    </section>
  );
}

export type { GroupSectionProps, UngroupedSectionProps };
export { GroupSection, UngroupedSection };
