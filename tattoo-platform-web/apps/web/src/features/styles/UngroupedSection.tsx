import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { UNGROUPED_HEADING_ID } from "./focusAfter.ts";
import type { StyleGroup } from "./groupsQueries.ts";
import { ActiveStyles } from "./StyleList.tsx";
import type { Style } from "./stylesQueries.ts";

const SECTION = "flex max-w-(--container-prose) flex-col gap-4";
const SECTION_TITLE = "min-w-0 flex-1 rounded-sm text-xl font-semibold break-words";

interface UngroupedSectionProps {
  studioSlug: string;
  values: readonly Style[];
  postGroups: readonly StyleGroup[];
  canEdit: boolean;
}

/** "Sem grupo": the values that belong to none, waiting to be moved into one. None are added here. */
function UngroupedSection({ studioSlug, values, postGroups, canEdit }: UngroupedSectionProps): ReactElement {
  return (
    <section aria-labelledby={UNGROUPED_HEADING_ID} className={SECTION}>
      <h2 id={UNGROUPED_HEADING_ID} tabIndex={-1} className={SECTION_TITLE}>
        {m.styles_ungrouped()}
      </h2>
      <ActiveStyles
        studioSlug={studioSlug}
        groupId={undefined}
        values={values}
        labelledBy={UNGROUPED_HEADING_ID}
        targets={postGroups}
        canEdit={canEdit}
      />
    </section>
  );
}

export type { UngroupedSectionProps };
export { UngroupedSection };
