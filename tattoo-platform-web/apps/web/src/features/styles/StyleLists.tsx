import type { ReactElement } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";

import { AddGroupForm } from "./AddGroupForm.tsx";
import { ArchivedStyles } from "./ArchivedStyles.tsx";
import { FocusAfter } from "./focusAfter.ts";
import { GroupSection } from "./GroupSection.tsx";
import { ReorderSaid } from "./ReorderStatus.tsx";
import { UngroupedSection } from "./UngroupedSection.tsx";
import { useGroups } from "./useGroups.ts";

interface StyleListsProps {
  studioSlug: string;
  canEdit: boolean;
}

/**
 * The groups with their values, once read: the active groups in order, then "Sem grupo" when a value
 * has none, the form to add a group (for the owner), and the archived groups and values.
 */
function StyleLists({ studioSlug, canEdit }: StyleListsProps): ReactElement {
  const { catalogue, active, postGroups, ungrouped, archivedGroups, archivedValues, reorder, focusAfter } =
    useGroups(studioSlug);
  if (catalogue.isPending || catalogue.isError) {
    return <LoadState isPending={catalogue.isPending} error={catalogue.error} failed={m.styles_failed} />;
  }
  const hasLoose = ungrouped.some(({ archived }) => !archived);
  return (
    <FocusAfter value={focusAfter}>
      {active.length === 0 && !hasLoose ? (
        <p className="text-base text-muted-foreground">{m.styles_empty()}</p>
      ) : undefined}
      {active.map((group, index) => (
        <GroupSection
          key={group.id}
          studioSlug={studioSlug}
          group={group}
          index={index}
          count={active.length}
          reorder={reorder}
          postGroups={postGroups}
          canEdit={canEdit}
        />
      ))}
      <ReorderSaid reorder={reorder} />
      {hasLoose ? (
        <UngroupedSection studioSlug={studioSlug} values={ungrouped} postGroups={postGroups} canEdit={canEdit} />
      ) : undefined}
      {canEdit ? <AddGroupForm studioSlug={studioSlug} /> : undefined}
      {archivedGroups.length === 0 && archivedValues.length === 0 ? undefined : (
        <ArchivedStyles studioSlug={studioSlug} groups={archivedGroups} values={archivedValues} canEdit={canEdit} />
      )}
    </FocusAfter>
  );
}

export type { StyleListsProps };
export { StyleLists };
