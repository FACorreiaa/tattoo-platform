import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useMemo } from "react";

import { formatNumber, plural } from "@/features/vip/vipFormat.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ModalDialog } from "@/ui/Dialog.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import type { Campaign } from "./campaignQueries.ts";
import { campaignFailureMessage, campaignsKey, sendCampaign } from "./campaignQueries.ts";

interface SendDialogProps {
  studioSlug: string;
  campaignId: string;
  /** How many clients the send reaches, from the preview. */
  eligible: number;
  /** The preview is being read again: its count may be about to change, so the send waits. */
  isDisabled?: boolean | undefined;
  onSent: (campaign: Campaign) => void;
}

interface ConfirmSendProps extends Omit<SendDialogProps, "eligible" | "isDisabled"> {
  close: () => void;
}

function ConfirmSend({ studioSlug, campaignId, onSent, close }: ConfirmSendProps): ReactElement {
  const queryClient = useQueryClient();
  const send = useMutation({
    mutationFn: () => sendCampaign(campaignId),
    onSuccess: (campaign) => {
      void queryClient.invalidateQueries({ queryKey: campaignsKey(studioSlug) });
      close();
      onSent(campaign);
    },
  });
  const { mutate } = send;
  const confirm = useCallback(() => {
    mutate();
  }, [mutate]);
  return (
    <>
      <p className="text-base text-muted-foreground">{m.campaign_send_confirm_body()}</p>
      {send.isError && !isStudioSwitch(send.error) ? (
        <ErrorNote>{campaignFailureMessage(send.error, () => m.campaign_send_failed())}</ErrorNote>
      ) : undefined}
      <div className="flex flex-wrap justify-end gap-3">
        <Button variant="ghost" onPress={close}>
          {m.campaign_send_cancel()}
        </Button>
        <Button variant="primary" isPending={send.isPending} onPress={confirm}>
          {m.campaign_send_confirm_action()}
        </Button>
      </div>
    </>
  );
}

/** "Enviar", then a confirm dialog naming how many clients it reaches. A send cannot be undone. */
function SendDialog({ studioSlug, campaignId, eligible, isDisabled = false, onSent }: SendDialogProps): ReactElement {
  const count = formatNumber(eligible);
  const title = plural(
    eligible,
    () => m.campaign_send_confirm_one({ count }),
    () => m.campaign_send_confirm_other({ count }),
  );
  const content = useCallback(
    (close: () => void) => (
      <ConfirmSend studioSlug={studioSlug} campaignId={campaignId} onSent={onSent} close={close} />
    ),
    [studioSlug, campaignId, onSent],
  );
  const trigger = useMemo(
    () => (
      <Button variant="primary" isDisabled={isDisabled}>
        {m.campaign_send()}
      </Button>
    ),
    [isDisabled],
  );
  return (
    <ModalDialog title={title} trigger={trigger}>
      {content}
    </ModalDialog>
  );
}

export type { SendDialogProps };
export { SendDialog };
