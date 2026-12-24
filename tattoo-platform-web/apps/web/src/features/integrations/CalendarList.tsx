import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";

import { CalendarChoice } from "./CalendarChoice.tsx";
import type { CalendarInfo } from "./calendarQueries.ts";
import { calendarFailureMessage, followRefusal, isConnectionOver, useConnectionQuery } from "./calendarQueries.ts";
import { ReadFailed } from "./ReadFailed.tsx";
import { useLastError } from "./useLastError.ts";

interface ListFailedProps {
  studioSlug: string;
  list: UseQueryResult<CalendarInfo[], unknown>;
  /** Why it was last not read. */
  error: unknown;
}

interface CalendarListProps {
  studioSlug: string;
  list: UseQueryResult<CalendarInfo[], unknown>;
  /** A choice is stored, and a job reads the calendars; `lastReadAt` is the reading before it. */
  onStored: (lastReadAt: string | undefined) => void;
}

/** While they load: "A carregar os teus calendários…". */
function Loading(): ReactElement {
  return <output className="text-base text-muted-foreground">{m.calendar_list_loading()}</output>;
}

/**
 * Why the calendars are not there, and the way to ask again. A refusal that says the connection changed has it read
 * again, which takes this away; only when that fails too is there something to say.
 */
function ListFailed({
  studioSlug,
  list: { errorUpdatedAt, refetch },
  error,
}: ListFailedProps): ReactElement | undefined {
  const queryClient = useQueryClient();
  const query = useConnectionQuery(studioSlug);
  const connection = useQuery({ ...query, enabled: false });
  const { refetch: readConnection } = connection;
  useRecheckWhenLost(error);
  useEffect(() => {
    followRefusal(queryClient, query.queryKey, error);
  }, [error, query, queryClient]);
  const ask = useCallback(async () => {
    const answer = isConnectionOver(error) ? await readConnection() : undefined;
    return answer === undefined || (answer.isSuccess && answer.data.status === "active") ? refetch() : answer;
  }, [error, readConnection, refetch]);
  if (isStudioSwitch(error)) {
    return undefined;
  }
  if (!isConnectionOver(error)) {
    return <ReadFailed error={error} why={calendarFailureMessage(error, () => m.calendar_list_failed())} ask={ask} />;
  }
  if (connection.error === null && connection.dataUpdatedAt <= errorUpdatedAt) {
    return <Loading />;
  }
  // Read again, and still there: then it is the calendars that did not come.
  const why = connection.error === null ? m.calendar_list_failed() : m.calendar_failed();
  return <ReadFailed error={error} why={why} ask={ask} />;
}

/** The calendars to choose from. Google is asked for them, so they come, or not, after the rest of the card. */
function CalendarList({ studioSlug, list, onStored }: CalendarListProps): ReactElement {
  const { data, error } = list;
  const lastError = useLastError(error);
  if (data === undefined) {
    return lastError === null ? <Loading /> : <ListFailed studioSlug={studioSlug} list={list} error={lastError} />;
  }
  return data.length === 0 ? (
    <p className="text-base text-muted-foreground">{m.calendar_list_empty()}</p>
  ) : (
    <CalendarChoice studioSlug={studioSlug} calendars={data} onStored={onStored} />
  );
}

export { CalendarList };
