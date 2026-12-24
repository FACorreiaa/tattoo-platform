import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";

import { ConsentForm } from "./ConsentForm.tsx";
import type { ConsentChannel } from "./consentQueries.ts";
import { CHANNEL_LABELS } from "./consentQueries.ts";

interface RecordConsentDialogProps {
  studioSlug: string;
  clientId: string;
  channel: ConsentChannel;
}

/**
 * "Registar consentimento de …" and its dialog: the exact wording the client agrees to (version
 * `consent-v1`), whether they gave or withdrew it, and how (proof, 3 to 500 characters). Any member may
 * record, a guest included, for the clients they can see.
 */
function RecordConsentDialog({ studioSlug, clientId, channel }: RecordConsentDialogProps): ReactElement {
  const content = useCallback(
    (close: () => void) => <ConsentForm studioSlug={studioSlug} clientId={clientId} channel={channel} close={close} />,
    [studioSlug, clientId, channel],
  );
  const label = CHANNEL_LABELS[channel]();
  const trigger = useMemo(() => <Button variant="secondary">{m.consent_record({ channel: label })}</Button>, [label]);
  return (
    <ModalDialog title={m.consent_dialog_title({ channel: label })} trigger={trigger}>
      {content}
    </ModalDialog>
  );
}

export type { RecordConsentDialogProps };
export { RecordConsentDialog };
