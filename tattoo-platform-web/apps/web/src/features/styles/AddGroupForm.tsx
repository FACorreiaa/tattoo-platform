import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { createStyleGroup } from "./groupsQueries.ts";
import { NameForm } from "./NameForm.tsx";

/** "Adicionar grupo": the new post group goes last. */
function AddGroupForm({ studioSlug }: { studioSlug: string }): ReactElement {
  return (
    <div className="max-w-(--container-prose) border-t border-border pt-6">
      <NameForm
        studioSlug={studioSlug}
        label={m.styles_group_name_label()}
        action={m.styles_group_add()}
        create={createStyleGroup}
      />
    </div>
  );
}

export { AddGroupForm };
