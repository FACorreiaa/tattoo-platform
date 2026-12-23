import type { ReactElement } from "react";
import { useCallback, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";

import type { Appointment } from "./agendaQueries.ts";
import { EditForm } from "./EditForm.tsx";
import { takeFocus } from "./takeFocus.ts";
import type { SessionDesk } from "./useSessionDesk.ts";

/** The button for the price, the deposit and the note, or their form in its place. */
function EditTerms({ session, desk }: { session: Appointment; desk: SessionDesk }): ReactElement {
  // Undefined until it is first opened: only a form that was closed gives focus back to its button.
  const [isEditing, setIsEditing] = useState<boolean>();
  const open = useCallback(() => {
    setIsEditing(true);
  }, []);
  const close = useCallback(() => {
    setIsEditing(false);
  }, []);
  return isEditing === true ? (
    <EditForm session={session} desk={desk} onSaved={close} onLeave={close} />
  ) : (
    <Button ref={isEditing === false ? takeFocus : undefined} className="self-start" onPress={open}>
      {m.session_edit()}
    </Button>
  );
}

export { EditTerms };
