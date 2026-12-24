import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";
import type { ButtonVariant } from "@/ui/buttonStyles.ts";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { SessionClient } from "./SessionLinks.tsx";
import type { AppointmentWarning } from "./sessionQueries.ts";
import { takeFocus } from "./takeFocus.ts";
import { TellClient } from "./TellClient.tsx";
import type { Said } from "./useSaid.ts";

const BOX = "flex max-w-(--container-prose) flex-col gap-4 rounded-md bg-card p-4 text-base";
const WORDS = "flex flex-col gap-1";

const WARNINGS: Readonly<Record<AppointmentWarning, () => string>> = {
  outside_hours: () => m.session_warning_hours(),
  over_busy: () => m.session_warning_busy(),
};

interface SessionNoteProps {
  said: Said;
  /** How much the message to the client weighs, once there is one: `primary` where it is the view's main action. */
  variant?: ButtonVariant;
}

/**
 * What was just done to the session, what the API warned about its time, which stopped nothing, and what the client
 * still has to be told. After a change made here the button that was pressed may be gone, so the words take focus.
 */
function SessionNote({ said, variant = "ghost" }: SessionNoteProps): ReactElement {
  const { text, warnings = [], news, client, isError = false, unsent, turn } = said;
  const words = (
    <>
      <span className="font-semibold">{text}</span>
      {warnings.map((warning) => (
        <span key={warning}>{WARNINGS[warning]()}</span>
      ))}
      {client === undefined ? undefined : (
        <>
          {client.created === undefined ? undefined : (
            <span>{client.created ? m.request_client_created() : m.request_client_matched()}</span>
          )}
          <SessionClient id={client.id}>{m.request_client_open({ name: client.name })}</SessionClient>
        </>
      )}
    </>
  );
  const tell = news === undefined ? undefined : <TellClient news={news} variant={variant} />;
  if (turn === 0) {
    return (
      <div className={BOX}>
        <output className={WORDS}>{words}</output>
        {tell}
      </div>
    );
  }
  return isError ? (
    <div ref={takeFocus} tabIndex={-1} className="flex max-w-(--container-prose) flex-col gap-4 text-base">
      <ErrorNote>{text}</ErrorNote>
      {unsent === undefined ? undefined : (
        <div className="flex flex-col gap-3">
          <p>{unsent.lead}</p>
          <p className="border-y border-border py-3 wrap-anywhere whitespace-pre-line select-all">{unsent.text}</p>
        </div>
      )}
      {tell}
    </div>
  ) : (
    <div ref={takeFocus} tabIndex={-1} className={BOX}>
      <p className={WORDS}>{words}</p>
      {tell}
    </div>
  );
}

export { SessionNote };
