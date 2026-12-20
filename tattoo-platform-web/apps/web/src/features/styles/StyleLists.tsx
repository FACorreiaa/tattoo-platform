import { useQuery } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useMemo } from "react";

import { LoadState } from "@/features/campaigns/LoadState.tsx";
import { m } from "@/paraglide/messages.js";

import { AddStyleForm } from "./AddStyleForm.tsx";
import { ArchivedStyles } from "./ArchivedStyles.tsx";
import { ActiveStyles } from "./StyleList.tsx";
import { stylesQuery } from "./stylesQueries.ts";

interface StyleListsProps {
  studioSlug: string;
  canEdit: boolean;
}

/** The lists, once read: the active styles (with the form to add one, for the owner), then the archived. */
function StyleLists({ studioSlug, canEdit }: StyleListsProps): ReactElement {
  const styles = useQuery(stylesQuery(studioSlug));
  const active = useMemo(() => (styles.data ?? []).filter(({ archived }) => !archived), [styles.data]);
  const archived = useMemo(() => (styles.data ?? []).filter((style) => style.archived), [styles.data]);
  if (styles.isPending || styles.isError) {
    return <LoadState isPending={styles.isPending} error={styles.error} failed={m.styles_failed} />;
  }
  return (
    <>
      <ActiveStyles studioSlug={studioSlug} active={active} archived={archived} canEdit={canEdit} />
      {canEdit ? <AddStyleForm studioSlug={studioSlug} /> : undefined}
      {archived.length === 0 ? undefined : (
        <ArchivedStyles studioSlug={studioSlug} archived={archived} canEdit={canEdit} />
      )}
    </>
  );
}

export type { StyleListsProps };
export { StyleLists };
