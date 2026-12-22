import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";

import { NameForm } from "./NameForm.tsx";
import { createStyle } from "./stylesQueries.ts";

/** "Adicionar valor": the new value goes last in its group. */
function AddStyleForm({ studioSlug, groupId }: { studioSlug: string; groupId: string }): ReactElement {
  const create = useCallback((name: string) => createStyle(name, groupId), [groupId]);
  return <NameForm studioSlug={studioSlug} label={m.styles_add_label()} action={m.styles_add()} create={create} />;
}

export { AddStyleForm };
