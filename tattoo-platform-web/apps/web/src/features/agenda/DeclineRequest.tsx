import type { ReactElement } from "react";
import { useCallback, useMemo, useState } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";

import { DeclineForm } from "./DeclineForm.tsx";
import type { DeclineFormProps } from "./DeclineForm.tsx";

/** "Recusar", then a dialog that asks first: a declined request does not come back. */
function DeclineRequest({
  request,
  when,
  fateOf,
  onDeclined,
  onOver,
}: Omit<DeclineFormProps, "close" | "onBusy">): ReactElement {
  const [isBusy, setIsBusy] = useState(false);
  const content = useCallback(
    (close: () => void) => (
      <DeclineForm
        request={request}
        when={when}
        fateOf={fateOf}
        onDeclined={onDeclined}
        onOver={onOver}
        onBusy={setIsBusy}
        close={close}
      />
    ),
    [fateOf, onDeclined, onOver, request, when],
  );
  const trigger = useMemo(() => <Button>{m.request_decline()}</Button>, []);
  return (
    <ModalDialog title={m.request_decline_title()} trigger={trigger} isBusy={isBusy} closeLabel={m.common_close()}>
      {content}
    </ModalDialog>
  );
}

export { DeclineRequest };
