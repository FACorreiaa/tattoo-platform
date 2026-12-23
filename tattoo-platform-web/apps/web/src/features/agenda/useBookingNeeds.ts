import { useQuery } from "@tanstack/react-query";
import { useSearch } from "@tanstack/react-router";
import { useCallback, useMemo } from "react";

import type { Intake } from "@/features/intakes/intakeQueries.ts";
import { intakeQuery, isIntakeGone } from "@/features/intakes/intakeQueries.ts";

import type { AgendaDays } from "./agendaDays.ts";
import { todayQuery } from "./agendaDays.ts";
import { idOf } from "./agendaSearch.ts";
import type { Service } from "./serviceQueries.ts";
import { servicesQuery } from "./serviceQueries.ts";

interface BookingNeeds {
  /** For the studio's zone and its artists. */
  agenda: AgendaDays | undefined;
  /** The ones that can still be chosen. */
  services: readonly Service[] | undefined;
  /** The lead in `?lead=`; undefined without one. */
  lead: Intake | "pending" | undefined;
  isLeadGone: boolean;
  /** Why one of them could not be read. */
  error: unknown;
  refetch: () => Promise<unknown>;
}

/** Everything the form of a new session starts from. */
function useBookingNeeds(studioSlug: string): BookingNeeds {
  const search: Readonly<Record<string, unknown>> = useSearch({ strict: false });
  const leadId = idOf(search["lead"]);
  const { data: agenda, error: agendaError, refetch: readAgenda } = useQuery(todayQuery(studioSlug));
  const { data: all, error: servicesError, refetch: readServices } = useQuery(servicesQuery(studioSlug));
  const {
    data: lead,
    error: leadError,
    refetch: readLead,
  } = useQuery({ ...intakeQuery(studioSlug, leadId ?? ""), enabled: leadId !== undefined });
  const services = useMemo(() => all?.filter(({ archived }) => !archived), [all]);
  const refetch = useCallback(
    () => Promise.all([readAgenda(), readServices(), ...(leadId === undefined ? [] : [readLead()])]),
    [leadId, readAgenda, readLead, readServices],
  );
  // What was read before still serves when a later read fails.
  const missing = [
    agenda === undefined ? agendaError : undefined,
    all === undefined ? servicesError : undefined,
    lead === undefined ? leadError : undefined,
  ];
  return {
    agenda,
    services,
    lead: leadId === undefined ? undefined : (lead ?? "pending"),
    isLeadGone: isIntakeGone(leadError),
    error: missing.find((error) => error instanceof Error),
    refetch,
  };
}

export { useBookingNeeds };
