import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";

import { DeclineForm } from "./DeclineForm.tsx";
import type { DeclineFormProps } from "./DeclineForm.tsx";

/** "Recusar", then a dialog that asks first: a declined request does not come back. */
function DeclineRequest({ request, when, onDeclined, onOvertaken }: Omit<DeclineFormProps, "close">): ReactElement {
  const content = useCallback(
    (close: () => void) => (
      <DeclineForm request={request} when={when} onDeclined={onDeclined} onOvertaken={onOvertaken} close={close} />
    ),
    [onDeclined, onOvertaken, request, when],
  );
  const trigger = useMemo(() => <Button>{m.request_decline()}</Button>, []);
  return (
    <ModalDialog title={m.request_decline_title()} trigger={trigger} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export { DeclineRequest };
