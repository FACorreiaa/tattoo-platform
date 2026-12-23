import type { ReactElement } from "react";

import { m } from "@/paraglide/messages.js";

import type { Appointment } from "./agendaQueries.ts";
import { Fact } from "./Fact.tsx";
import { timeLeftText } from "./requestText.ts";
import { useMinutesLeft } from "./useMinutesLeft.ts";

/** How long the studio still has to answer; nothing for what is not a request. */
function TimeLeftFact({ session }: { session: Appointment }): ReactElement {
  const minutes = useMinutesLeft(session);
  return <Fact label={m.request_time_left()}>{minutes === undefined ? undefined : timeLeftText(minutes)}</Fact>;
}

export { TimeLeftFact };
