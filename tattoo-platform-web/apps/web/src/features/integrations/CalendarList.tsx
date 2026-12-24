import { useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactElement } from "react";
import { useCallback, useEffect } from "react";

import { useRecheckWhenLost } from "@/features/campaigns/useRecheckWhenLost.ts";
import { isStudioSwitch } from "@/lib/apiFailure.ts";
import { m } from "@/paraglide/messages.js";
import { Button } from "@/ui/Button.tsx";
import { ErrorNote } from "@/ui/ErrorNote.tsx";

import { CalendarChoice } from "./CalendarChoice.tsx";
import type { CalendarInfo } from "./calendarQueries.ts";
import { calendarFailureMessage, followRefusal, isConnectionOver } from "./calendarQueries.ts";

interface CalendarListProps {
  studioSlug: string;
  list: UseQueryResult<CalendarInfo[], unknown>;
}

/** Why the calendars are not there, and the way to ask again. */
function ListFailed({ studioSlug, list: { error, refetch } }: CalendarListProps): ReactElement | undefined {
  const queryClient = useQueryClient();
  useRecheckWhenLost(error);
  useEffect(() => {
    followRefusal(queryClient, studioSlug, error);
  }, [error, queryClient, studioSlug]);
  const retry = useCallback(() => {
    void refetch();
  }, [refetch]);
  if (isStudioSwitch(error) || isConnectionOver(error)) {
    return undefined;
  }
  return (
    <div className="flex flex-col items-start gap-4">
      <ErrorNote>{calendarFailureMessage(error, () => m.calendar_list_failed())}</ErrorNote>
      <Button onPress={retry}>{m.common_retry()}</Button>
    </div>
  );
}

/** The calendars to choose from. Google is asked for them, so they come, or not, after the rest of the card. */
function CalendarList({ studioSlug, list }: CalendarListProps): ReactElement {
  const { data, isPending } = list;
  if (isPending) {
    return <output className="text-base text-muted-foreground">{m.calendar_list_loading()}</output>;
  }
  if (data === undefined) {
    return <ListFailed studioSlug={studioSlug} list={list} />;
  }
  return data.length === 0 ? (
    <p className="text-base text-muted-foreground">{m.calendar_list_empty()}</p>
  ) : (
    <CalendarChoice studioSlug={studioSlug} calendars={data} />
  );
}

export { CalendarList };
