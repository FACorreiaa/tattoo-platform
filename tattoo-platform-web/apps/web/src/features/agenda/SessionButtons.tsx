import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { ChangeButtonsProps } from "./ChangeButtons.tsx";
import { ChangeButtons } from "./ChangeButtons.tsx";
import { newsByHand } from "./clientNews.ts";
import { OutcomeButtons } from "./OutcomeButtons.tsx";
import type { SessionActions } from "./sessionActions.ts";
import { TellClient } from "./TellClient.tsx";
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
  // The way to tell a client without an email that a session is on, for as long as it is ahead (ruling R46).
  const news = session.status === "confirmed" ? newsByHand(session, "confirmed") : undefined;
  const isAsked = canComplete && canMiss;
  const outcomes = <OutcomeButtons actions={actions} desk={desk} writes={writes} />;
  return (
    <div className="flex flex-col gap-3">
      {/* What was just done may have a message of its own, which is the one to send. A changed session has another. */}
      {news === undefined || desk.said?.news !== undefined ? undefined : (
        <div className="max-w-(--container-prose) pb-3 text-base">
          <TellClient key={session.revision} news={news} />
        </div>
      )}
      {isAsked ? (
        <>
          <h2 className="text-xl font-semibold">{m.session_outcome_title()}</h2>
          <div className="flex flex-wrap gap-3">{outcomes}</div>
        </>
      ) : undefined}
      <div className="flex flex-wrap gap-3 empty:hidden">
        {isAsked ? undefined : outcomes}
        {whatsappUrl === undefined ? undefined : (
          <WhatsAppLink
            url={whatsappUrl}
            variant={isAsked || isCorrection || news !== undefined ? "ghost" : "primary"}
          />
        )}
        {canChange ? <ChangeButtons session={session} when={when} desk={desk} writes={writes} /> : undefined}
      </div>
    </div>
  );
}

export { SessionButtons };
