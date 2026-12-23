import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import { PanelForm } from "./PanelForm.tsx";
import { TimeFields } from "./TimeFields.tsx";
import type { Moving } from "./useMoveForm.ts";
import { useMoveForm } from "./useMoveForm.ts";

/** "Mudar hora", in place: a new time, and another artist when there are several. */
function MoveForm(props: Moving): ReactElement {
  const { artists, timeZone } = props.agenda;
  const { leave } = props.desk;
  const { form, draft } = useMoveForm(props);
  return (
    <PanelForm title={m.session_move()} form={form} variant="primary" onLeave={leave}>
      <TimeFields draft={draft} patch={form.patch} errors={form.errors} timeZone={timeZone} artists={artists} />
    </PanelForm>
  );
}

export { MoveForm };
