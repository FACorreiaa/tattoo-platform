import type { ReactElement } from "react";
import { useCallback } from "react";

import { m } from "@/paraglide/messages.js";

import { NotifyClient } from "./NotifyClient.tsx";
import { PanelForm } from "./PanelForm.tsx";
import { TimeFields } from "./TimeFields.tsx";
import type { Moving } from "./useMoveForm.ts";
import { useMoveForm } from "./useMoveForm.ts";

/** "Mudar hora", in place: a new time, and another artist when there is one. */
function MoveForm(props: Moving): ReactElement {
  const { artists, timeZone } = props.agenda;
  const { leave } = props.desk;
  const { form, draft, reach } = useMoveForm(props);
  const setTold = useCallback(
    (isTold: boolean) => {
      form.patch({ isTold });
    },
    [form],
  );
  return (
    <PanelForm title={m.session_move()} form={form} variant="primary" onLeave={leave}>
      <TimeFields
        draft={draft}
        patch={form.patch}
        errors={form.errors}
        timeZone={timeZone}
        artists={artists}
        current={props.session.artistId}
      />
      <NotifyClient reach={reach} isSelected={draft.isTold} onChange={setTold} />
    </PanelForm>
  );
}

export { MoveForm };
