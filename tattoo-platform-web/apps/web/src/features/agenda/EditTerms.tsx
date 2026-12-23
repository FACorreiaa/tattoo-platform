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
  // The session as it was when the form opened: against a newer one, what nobody touched would look changed.
  const [edited, setEdited] = useState<Appointment | "closed">();
  const open = useCallback(() => {
    setEdited(session);
  }, [session]);
  const close = useCallback(() => {
    setEdited("closed");
  }, []);
  return typeof edited === "object" ? (
    <EditForm session={edited} desk={desk} onSaved={close} onLeave={close} />
  ) : (
    // Only a form that was closed gives focus back to its button.
    <Button ref={edited === "closed" ? takeFocus : undefined} className="self-start" onPress={open}>
      {m.session_edit()}
    </Button>
  );
}

export { EditTerms };
