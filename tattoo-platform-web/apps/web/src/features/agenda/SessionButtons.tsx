import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { ChangeButtonsProps } from "./ChangeButtons.tsx";
import { ChangeButtons } from "./ChangeButtons.tsx";
import { OutcomeButtons } from "./OutcomeButtons.tsx";
import type { SessionActions } from "./sessionActions.ts";
import { useSessionWrites } from "./useSessionWrites.ts";
import { WhatsAppLink } from "./WhatsAppLink.tsx";

interface SessionButtonsProps extends Omit<ChangeButtonsProps, "writes"> {
  actions: SessionActions;
}

/** What the studio can do with the session as it stands: writing to the client comes first until it has started. */
function SessionButtons({ session, when, actions, desk }: SessionButtonsProps): ReactElement {
  const writes = useSessionWrites(session, desk);
  const { canChange, canComplete, canMiss, isCorrection } = actions;
  const { whatsappUrl } = session;
  const isAsked = canComplete && canMiss;
  const outcomes = <OutcomeButtons actions={actions} desk={desk} writes={writes} />;
  return (
    <div className="flex flex-col gap-3">
      {isAsked ? (
        <>
          <h2 className="text-xl font-semibold">{m.session_outcome_title()}</h2>
          <div className="flex flex-wrap gap-3">{outcomes}</div>
        </>
      ) : undefined}
      <div className="flex flex-wrap gap-3 empty:hidden">
        {isAsked ? undefined : outcomes}
        {whatsappUrl === undefined ? undefined : (
          <WhatsAppLink url={whatsappUrl} variant={isAsked || isCorrection ? "ghost" : "primary"} />
        )}
        {canChange ? <ChangeButtons session={session} when={when} desk={desk} writes={writes} /> : undefined}
      </div>
    </div>
  );
}

export { SessionButtons };
