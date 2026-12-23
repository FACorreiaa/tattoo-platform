import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { newsByHand } from "./clientNews.ts";
import { TellClient } from "./TellClient.tsx";

const ENDS: Readonly<Partial<Record<Appointment["status"], () => string>>> = {
  declined: () => m.request_end_declined(),
  expired: () => m.request_end_expired(),
};

interface RequestEndProps {
  session: Appointment;
  /** It ran out on this page, and the API was not asked since: it has no message about it yet. */
  isLapsed: boolean;
}

/** How a request ended without a session, and, for whoever has no email, the message about it. */
function RequestEnd({ session, isLapsed }: RequestEndProps): ReactElement | undefined {
  const { status } = session;
  const say = ENDS[status];
  if (say === undefined) {
    return undefined;
  }
  const isTellable = !isLapsed && (status === "declined" || status === "expired");
  const news = isTellable ? newsByHand(session, status) : undefined;
  return (
    <div className="flex max-w-(--container-prose) flex-col gap-4 text-base">
      <p>{say()}</p>
      {news === undefined ? undefined : <TellClient news={news} />}
    </div>
  );
}

export { RequestEnd };
